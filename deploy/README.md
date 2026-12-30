# Deploying Sapik

```
push to main (backend/ or frontend/, each builds only its own image; deploy/ also redeploys)
  → GitHub Actions: tests, Docker image published on registry.schawnndev.fr (tags latest and sha-<commit>; a v* tag publishes :<version> of the backend)
  → signed call to the Komodo webhook
  → Komodo pulls the new images and restarts the stack
```

The stack ([`compose.yaml`](compose.yaml)) serves https://sapik.freits.fr with two containers:

- **backend**: the API, with the SQLite database, the pictures and the nightly backups in
  `/home/dev/matthieu/sapik/data`.
- **frontend**: the app, which also forwards `/api` to the backend. It is the only one on the `proxy`
  network of [caddy-docker-proxy](https://github.com/lucaslorentz/caddy-docker-proxy), whose `caddy.*`
  labels give Caddy the domain, the certificate (Cloudflare DNS challenge with `CF_TOKEN_FREITS`) and
  the upstream. No port is published.

## 1. The Komodo stack

- **Source**: Git repo `Zapharaos/sapik`, branch `main`, run directory `deploy`, file `compose.yaml`.
- **Variables**: `BACK_TAG=latest` and `FRONT_TAG=latest`.
- **Registry**: the Komodo account of `registry.schawnndev.fr`.

The DNS record of `sapik.freits.fr` must point to the server in Cloudflare. Caddy picks the site up from
the labels once the stack runs.

### Bringing your existing data

Before the first deployment, create the folders and copy your local `backend/data` folder
(`sapik.db`, `uploads`, `brands`) into them, with the local backend stopped:

```bash
ssh dev@server mkdir -p /home/dev/matthieu/sapik/data /home/dev/matthieu/sapik/logs
```

```bash
scp -r backend/data/* dev@server:/home/dev/matthieu/sapik/data/
```

### The first account

Deploy the stack once. While there is no account, the backend prints a link to create the administrator
account, in the stack's logs (backend service):

```
No account yet: create the administrator account by opening https://sapik.freits.fr/invite/...
```

Open it: this first account is the administrator and takes over the trips created before accounts.
Then invite people from **My account → Invitations**.

### Forgotten passwords

Sapik sends no email. When someone forgets their password, an administrator makes them a link from
**My account → Accounts** (key button) and sends it to them; it works once, for 48 hours
(`auth.reset_hours`). An administrator who forgot their own password gets a link from the server:

```bash
docker exec sapik-backend-1 ./sapik-backend reset-password you@example.com
```

(or the same command in the backend container from Komodo’s terminal).

## 2. Deploying on every push

In the stack's **Config → Webhooks**, copy the **deploy** URL
(`https://<komodo>/listener/github/stack/<id>/deploy`). Then, in the GitHub repository,
**Settings → Secrets and variables → Actions**, add:

- `KOMODO_WEBHOOK_URL`: that URL;
- `KOMODO_WEBHOOK_SECRET`: the webhook secret of your Komodo (`KOMODO_WEBHOOK_SECRET` of Komodo core,
  or the custom secret set on the stack);
- `REGISTRY_USER` and `REGISTRY_PASSWORD`: an account allowed to push to `registry.schawnndev.fr`.

The workflows call the webhook once the image is published. Do not also add a GitHub webhook to the
repository settings: it would redeploy before the new image exists.

Database migrations run by themselves when the backend starts.

### Rolling back

Set `BACK_TAG` or `FRONT_TAG` to an older image: `sha-<commit>` or, for the backend, a version tag
(`v1.2.0`, published by pushing that git tag), and deploy; set it back to `latest`
afterwards. A push only publishes an image of the parts it changed.

## Backups

Every night at 03:30 (Paris time), the backend copies the database and the pictures to
`/home/dev/matthieu/sapik/data/backups/<date>`, keeping the last 14 (`backup.*` in `backend/config/config.yaml`,
or `SAPIK_BACKUP_*` variables).

These copies stay on the same disk: also copy them elsewhere now and then, e.g. from your computer:

```bash
rsync -a dev@server:/home/dev/matthieu/sapik/data/backups/ ./sapik-backups/
```

To restore one, stop the stack, put the backup's `sapik.db` and `uploads` back in the data folder, and
deploy again.
