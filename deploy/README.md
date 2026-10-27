# Deploying Sapik

```
push to main (sapik-backend or sapik-ui)
  → GitHub Actions: tests, Docker image published on GHCR (tags latest and sha-<commit>; a v* tag publishes :<version>)
  → signed call to the Komodo webhook
  → Komodo pulls the new images and restarts the stack
```

The stack (`compose.yaml`) has two containers:

- **backend**: the API, with the SQLite database, the pictures and the nightly backups in `SAPIK_DATA_DIR`.
- **ui**: the app, which also forwards `/api` to the backend. It is the only one on the network shared
  with [caddy-docker-proxy](https://github.com/lucaslorentz/caddy-docker-proxy), and its `caddy.*` labels
  give Caddy the domain, the certificate (Let's Encrypt, Cloudflare DNS challenge) and the upstream.
  No port is published.

## 1. Caddy

Nothing to change in Caddy: it picks the site up from the labels once the stack runs. Make sure that:

- `SAPIK_DOMAIN` has a DNS record in Cloudflare pointing to the server;
- `CADDY_CF_TOKEN_VAR` is the name of the variable holding the Cloudflare token **in the Caddy
  container** (e.g. `CF_TOKEN_FREITS`);
- `PROXY_NETWORK` is the external network Caddy watches (`proxy`).

## 2. The Komodo stack

In Komodo, create a **Stack**:

- **Server**: your VPS.
- **Source**: Git repo `Zapharaos/sapik-backend`, branch `main`, run directory `deploy`, file `compose.yaml`.
- **Environment**: the variables of [`.env.example`](.env.example): domain, Let's Encrypt email, Caddy
  settings, and `SAPIK_DATA_DIR` / `SAPIK_LOGS_DIR` set to folders of the server (e.g. `/opt/sapik/data`).

The images are on GHCR. They are private when first published: either make them public (on GitHub,
**Packages → sapik-backend / sapik-ui → Package settings → Change visibility**), or add in Komodo a
GHCR registry account with a token that can read packages (`read:packages`), and select it in the stack.

### Bringing your existing data

Before the first deployment, copy your local `sapik-backend/data` folder (`sapik.db`, `uploads`,
`brands`) into `SAPIK_DATA_DIR` on the server, with the local backend stopped. For example:

```bash
scp -r data/* you@server:/opt/sapik/data/
```

### The first account

Deploy the stack once. While there is no account, the backend prints a link to create the administrator
account, in the stack's logs (backend service):

```
No account yet: create the administrator account by opening https://sapik.example.com/invite/...
```

Open it: this first account is the administrator and takes over the trips created before accounts.
Then invite people from **My account → Invitations**.

## 3. Deploying on every push

In the stack's **Config → Webhooks**, copy the **deploy** URL
(`https://<komodo>/listener/github/stack/<id>/deploy`). Then, in **both** GitHub repositories,
**Settings → Secrets and variables → Actions**, add:

- `KOMODO_WEBHOOK_URL`: that URL;
- `KOMODO_WEBHOOK_SECRET`: the webhook secret of your Komodo (`KOMODO_WEBHOOK_SECRET` of Komodo core,
  or the custom secret set on the stack).

The `Deploy` workflow calls the webhook once the image is published. Do not also add a GitHub webhook
to the repository settings: it would redeploy before the new image exists.

Database migrations run by themselves when the backend starts.

### Rolling back

Set `SAPIK_BACKEND_TAG` or `SAPIK_UI_TAG` to an older image of that repository, `sha-<commit>` or a
version tag (`v1.2.0`, published by pushing that git tag), in the stack's environment and deploy; set it
back to `latest` afterwards.

## Backups

Every night at 03:30 (time zone `TZ`), the backend copies the database and the pictures to
`SAPIK_DATA_DIR/backups/<date>`, keeping the last 14 (`backup.*` in `config/config.yaml`, or
`SAPIK_BACKUP_*` variables).

These copies stay on the same disk: also copy them elsewhere now and then, e.g. from your computer:

```bash
rsync -a you@server:/opt/sapik/data/backups/ ./sapik-backups/
```

To restore one, stop the stack, put the backup's `sapik.db` and `uploads` back in `SAPIK_DATA_DIR`,
and deploy again.

## Without Komodo

On any server with Docker, next to `compose.yaml`:

```bash
cp .env.example .env   # then edit it
docker compose pull && docker compose up -d
```
