# Deploying Sapik

```
push to main (sapik-backend or sapik-ui)
  → GitHub Actions: tests, Docker image published on GHCR (tags latest and the commit SHA)
  → signed call to the Komodo webhook
  → Komodo pulls the new images and restarts the stack
```

The stack (`compose.yaml`) has two containers:

- **backend**: the API, with the SQLite database, the pictures and the nightly backups in `SAPIK_DATA_DIR`.
- **ui**: the app, which also forwards `/api` to the backend. It listens on `127.0.0.1:SAPIK_PORT` only:
  your reverse proxy (Caddy) handles HTTPS and forwards to it.

## 1. Caddy

Add a site to your Caddyfile, then reload Caddy:

```
sapik.example.com {
	reverse_proxy 127.0.0.1:8090
}
```

If your Caddy itself runs in Docker, `127.0.0.1` is the Caddy container, not the server. Put the
`ui` service on Caddy's network instead and point at it by name: in `compose.yaml`, add to `ui`

```yaml
    networks: [default, caddy]
```

and at the end of the file

```yaml
networks:
  caddy:
    external: true
    name: <name of Caddy's network>
```

then use `reverse_proxy <stack name>-ui-1:80` in the Caddyfile.

## 2. The Komodo stack

In Komodo, create a **Stack**:

- **Server**: your VPS.
- **Source**: Git repo `Zapharaos/sapik-backend`, branch `main`, run directory `deploy`, file `compose.yaml`.
- **Environment**: the variables of [`.env.example`](.env.example), with your domain, and `SAPIK_DATA_DIR`
  / `SAPIK_LOGS_DIR` set to folders of the server (e.g. `/opt/sapik/data`).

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

Set `SAPIK_TAG` to the commit SHA of a previous version in the stack's environment and deploy; set it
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
