// Production server of the frontend image: serves the built app and forwards /api to the backend,
// so the whole stack has one entry point (same origin: no CORS). HTTPS is done by the reverse proxy in front.
// No dependencies: node:http only.
import { createReadStream, readFileSync, statSync } from 'node:fs';
import { createServer, request } from 'node:http';
import { extname, join, normalize, sep } from 'node:path';
import { pipeline } from 'node:stream';
import { gzipSync } from 'node:zlib';

const PORT = Number(process.env.PORT || 4000);
const API = new URL(process.env.API_PROXY_TARGET || 'http://backend:3000');
const ROOT = join(import.meta.dirname, 'browser');

const SECURITY_HEADERS = {
  'X-Content-Type-Options': 'nosniff',
  'X-Frame-Options': 'DENY',
  // Participant and invitation links carry secrets: never send them to other sites.
  'Referrer-Policy': 'no-referrer',
  'X-Robots-Tag': 'noindex, nofollow',
  'Permissions-Policy': 'camera=(), microphone=(), geolocation=()',
};

// For the pages only: the service worker, which fetches the fonts and the SSO icon, has its own script file.
// PrimeNG adds its styles in the page, hence 'unsafe-inline' for them; scripts only come from the app.
const CSP = [
  "default-src 'self'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
  "font-src 'self' https://fonts.gstatic.com",
  // blob: pictures about to be sent; data: QR code; https: icon of the SSO provider
  "img-src 'self' blob: data: https:",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join('; ');

const TYPES = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json',
  '.webmanifest': 'application/manifest+json',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.webp': 'image/webp',
  '.jpg': 'image/jpeg',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.txt': 'text/plain; charset=utf-8',
};

const COMPRESSIBLE = new Set(['.html', '.js', '.css', '.json', '.webmanifest', '.svg', '.txt']);
/** Compressed files by path: the image's files never change, so each is compressed once. */
const gzipped = new Map();

const HASHED = /-[0-9A-Z]{8}\.(js|css)$/;
/** Always checked, so that a new version is picked up. */
const ENTRY = new Set(['index.html', 'ngsw.json', 'ngsw-worker.js', 'safety-worker.js'].map((f) => join(ROOT, f)));

function proxy(req, res) {
  // Append the peer address, like any proxy (the backend counts trusted proxies from the right)
  const xff = req.headers['x-forwarded-for'];
  const peer = req.socket.remoteAddress ?? '';
  const headers = { ...req.headers, 'x-forwarded-for': xff ? `${xff}, ${peer}` : peer };
  const upstream = request(
    { host: API.hostname, port: API.port || 80, method: req.method, path: req.url, headers },
    (up) => {
      res.writeHead(up.statusCode, up.headers);
      // Unlike pipe, pipeline closes the other side when one breaks: a cut answer must not look complete, or hang.
      pipeline(up, res, () => {});
    },
  );
  upstream.on('error', () => {
    if (res.headersSent) res.destroy();
    else res.writeHead(502).end();
  });
  res.on('close', () => {
    if (!res.writableFinished) upstream.destroy(); // the client left
  });
  req.pipe(upstream);
}

function file(path) {
  try {
    const st = statSync(path);
    return st.isFile() ? st : null;
  } catch {
    return null;
  }
}

function serveStatic(req, res) {
  if (req.method !== 'GET' && req.method !== 'HEAD') {
    res.writeHead(405, { Allow: 'GET, HEAD' }).end();
    return;
  }
  let pathname;
  try {
    pathname = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  } catch {
    res.writeHead(400).end();
    return;
  }
  let path = normalize(join(ROOT, pathname));
  // Path traversal: never leave the app folder.
  if (path !== ROOT && !path.startsWith(ROOT + sep)) {
    res.writeHead(404).end();
    return;
  }
  let st = file(path);
  // Client-side routes all serve the app.
  if (!st) {
    path = join(ROOT, 'index.html');
    st = file(path);
  }
  const compressible = COMPRESSIBLE.has(extname(path));
  let body = null;
  if (compressible && /\bgzip\b/.test(req.headers['accept-encoding'] ?? '')) {
    body = gzipped.get(path) ?? gzipSync(readFileSync(path), { level: 9 });
    gzipped.set(path, body);
    res.setHeader('Content-Encoding', 'gzip');
  }
  if (compressible) res.setHeader('Vary', 'Accept-Encoding');
  if (extname(path) === '.html') res.setHeader('Content-Security-Policy', CSP);
  res.writeHead(200, {
    'Content-Type': TYPES[extname(path)] || 'application/octet-stream',
    'Content-Length': body ? body.length : st.size,
    // Bundles have hashed names: cache them for good; the entry points are always checked.
    'Cache-Control': HASHED.test(path)
      ? 'public, max-age=31536000, immutable'
      : ENTRY.has(path)
        ? 'no-cache'
        : 'public, max-age=3600',
  });
  if (req.method === 'HEAD') res.end();
  else if (body) res.end(body);
  else pipeline(createReadStream(path), res, () => {}); // closes the file when the client leaves
}

// An upload may last up to an hour (Node cuts a request after 5 minutes by default): pictures and backups on a slow connection.
createServer({ requestTimeout: 3_600_000 }, (req, res) => {
  for (const [k, v] of Object.entries(SECURITY_HEADERS)) res.setHeader(k, v);
  if (req.url === '/health' || req.url === '/api' || req.url.startsWith('/api/')) proxy(req, res);
  else serveStatic(req, res);
}).listen(PORT, () => console.log(`frontend on :${PORT}, /api -> ${API.origin}`));
