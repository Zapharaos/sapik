// Checks server.mjs against a fake app folder and backend: node --test server.test.mjs
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, get } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { gunzipSync } from 'node:zlib';

const JS = 'console.log("hello");\n'.repeat(5000);
const dir = mkdtempSync(join(tmpdir(), 'sapik-server-'));
let backend, server, base;
let upstreamClosed;

/** Resolves with the answer, its body and whether it arrived whole. */
function fetchRaw(path, headers = {}) {
  return new Promise((resolve, reject) => {
    get(base + path, { headers, agent: false }, (res) => {
      const chunks = [];
      res.on('data', (c) => chunks.push(c));
      res.on('error', () => {});
      res.on('close', () => resolve({ res, body: Buffer.concat(chunks), complete: res.complete }));
    }).on('error', reject);
  });
}

before(async () => {
  mkdirSync(join(dir, 'browser'));
  copyFileSync(join(import.meta.dirname, 'server.mjs'), join(dir, 'server.mjs'));
  writeFileSync(join(dir, 'browser', 'index.html'), '<!doctype html><title>app</title>');
  writeFileSync(join(dir, 'browser', 'main-ABCDEFGH.js'), JS);
  writeFileSync(join(dir, 'browser', 'ngsw.json'), '{}');
  writeFileSync(join(dir, 'browser', 'photo.png'), Buffer.alloc(5_000_000));

  backend = createServer((req, res) => {
    if (req.url === '/api/cut') {
      res.writeHead(200);
      res.write('half', () => setTimeout(() => req.socket.destroy(), 50));
    } else if (req.url === '/api/slow') {
      req.socket.on('close', () => upstreamClosed());
    } else if (req.url === '/api/xff') res.end(req.headers['x-forwarded-for']);
    else res.end('ok');
  }).listen(0, '127.0.0.1');
  await once(backend, 'listening');

  const probe = createServer().listen(0, '127.0.0.1');
  await once(probe, 'listening');
  const port = probe.address().port;
  await new Promise((done) => probe.close(done));
  base = `http://127.0.0.1:${port}`;
  server = spawn(process.execPath, [join(dir, 'server.mjs')], {
    env: { ...process.env, PORT: String(port), API_PROXY_TARGET: `http://127.0.0.1:${backend.address().port}` },
    stdio: ['ignore', 'pipe', 'inherit'],
  });
  await once(server.stdout, 'data');
});

after(async () => {
  server.kill();
  await once(server, 'exit');
  backend.closeAllConnections();
  backend.close();
  rmSync(dir, { recursive: true, force: true });
});

test('compresses text for the clients that accept it', { timeout: 10_000 }, async () => {
  for (let i = 0; i < 2; i++) {
    const { res, body } = await fetchRaw('/main-ABCDEFGH.js', { 'accept-encoding': 'br, gzip' });
    assert.equal(res.headers['content-encoding'], 'gzip');
    assert.equal(Number(res.headers['content-length']), body.length);
    assert.ok(body.length < JS.length / 5);
    assert.equal(gunzipSync(body).toString(), JS);
  }
  const plain = await fetchRaw('/main-ABCDEFGH.js');
  assert.equal(plain.res.headers['content-encoding'], undefined);
  assert.equal(plain.res.headers.vary, 'Accept-Encoding');
  assert.equal(plain.body.toString(), JS);
  const image = await fetchRaw('/photo.png', { 'accept-encoding': 'gzip' });
  assert.equal(image.res.headers['content-encoding'], undefined);
  assert.equal(image.body.length, 5_000_000);
  const route = await fetchRaw('/trips/1', { 'accept-encoding': 'gzip' });
  assert.match(gunzipSync(route.body).toString(), /<title>app/);
});

test('the entry points are always checked, the bundles cached for good', { timeout: 10_000 }, async () => {
  for (const path of ['/', '/trips/1', '/ngsw.json']) {
    assert.equal((await fetchRaw(path)).res.headers['cache-control'], 'no-cache', path);
  }
  assert.match((await fetchRaw('/main-ABCDEFGH.js')).res.headers['cache-control'], /immutable/);
});

test('the pages only run the scripts of the app', { timeout: 10_000 }, async () => {
  assert.match((await fetchRaw('/trips/1')).res.headers['content-security-policy'], /script-src 'self';/);
  assert.equal((await fetchRaw('/main-ABCDEFGH.js')).res.headers['content-security-policy'], undefined);
});

test('forwards /health, and /api with the address of the client added', { timeout: 10_000 }, async () => {
  assert.equal((await fetchRaw('/health')).body.toString(), 'ok');
  const { body } = await fetchRaw('/api/xff', { 'x-forwarded-for': '203.0.113.7' });
  assert.match(body.toString(), /^203\.0\.113\.7, (::ffff:)?127\.0\.0\.1$/);
});

test('an answer the backend cuts short ends, and is not taken for a whole one', { timeout: 10_000 }, async () => {
  assert.equal((await fetchRaw('/api/ok')).body.toString(), 'ok');
  const { complete } = await fetchRaw('/api/cut');
  assert.equal(complete, false);
  assert.equal((await fetchRaw('/api/ok')).body.toString(), 'ok');
});

test('a client that leaves ends the request to the backend', { timeout: 10_000 }, async () => {
  const closed = new Promise((resolve) => (upstreamClosed = resolve));
  const req = get(base + '/api/slow', { agent: false }).on('error', () => {});
  setTimeout(() => req.destroy(), 200);
  await closed;
});

test('an aborted download closes its file', { timeout: 30_000, skip: process.platform !== 'linux' && 'reads /proc' }, async () => {
  const { readdirSync } = await import('node:fs');
  const open = () => readdirSync(`/proc/${server.pid}/fd`).length;
  const start = open();
  for (let i = 0; i < 50; i++) {
    await new Promise((resolve) => {
      get(base + '/photo.png', { agent: false }, (res) => {
        res.once('data', () => res.destroy());
        res.once('close', resolve);
        res.on('error', () => {});
      }).on('error', () => {});
    });
  }
  await new Promise((resolve) => setTimeout(resolve, 500));
  assert.ok(open() < start + 10, `${start} files open before, ${open()} after`);
});
