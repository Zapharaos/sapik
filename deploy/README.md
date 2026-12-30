# Self-hosting Sapik

Prebuilt images are published on GHCR (GitHub Container Registry). Nothing is built on the server: it runs fixed tags.

| Image | Content |
|---|---|
| `ghcr.io/zapharaos/sapik-backend` | Backend (API); applies the database migrations of its version on start |
| `ghcr.io/zapharaos/sapik-frontend` | Web app (Caddy), also forwards `/api` to the backend |

Tags: `vX.Y.Z` for releases, `sha-<commit>` for every commit on `main`. There is no `latest`: always pin a version.

## Install

Requirements: Docker with Compose v2, and a reverse proxy with HTTPS in front of the app.

The repository is private, so its images are too: create a GitHub token (classic) with the `read:packages` scope only,
then `docker login ghcr.io -u <github-user>` with the token as password.

```sh
git clone https://github.com/Zapharaos/sapik.git
cd sapik/deploy
cp .env.example .env && chmod 600 .env   # then fill in the public URL
./deploy.sh <version>
```

The app listens on `127.0.0.1:SAPIK_PORT` (default port `8080`): point your reverse proxy to it, or use an override (below).
The database, the pictures and the nightly backups live in `deploy/data`.

### The first account

While there is no account, the backend prints a link to create the administrator account (`docker compose logs backend`).
Then invite people from **My account → Invitations**.

### Moving from another server

Before the first `./deploy.sh`, stop the old backend, then copy its whole `data` folder (`sapik.db*`, `uploads`, `brands`,
`backups`) to `deploy/data`. Accounts and trips come with it. Keep the old server's copy until the new one is checked.

## Host-specific settings

`docker compose` automatically merges a `compose.override.yml` placed next to `compose.yml`. It is ignored by git:
put there what only concerns your server. Example, behind a Traefik that reads Docker labels on a `proxy` network:

```yaml
services:
  frontend:
    ports: !reset []          # reached through the reverse proxy network only
    networks: [default, proxy]
    labels:
      traefik.enable: "true"
      traefik.docker.network: proxy
      traefik.http.routers.sapik.rule: Host(`sapik.example.com`)
      traefik.http.routers.sapik.entrypoints: websecure
      traefik.http.services.sapik.loadbalancer.server.port: "80"
networks:
  proxy:
    external: true
```

## Update

```sh
./deploy.sh v1.2.0           # same tag for backend and frontend
./deploy.sh v1.2.0 v1.1.0    # different frontend tag
```

Each run pulls the images, stops the backend, copies the database to `backups/` (the last 20 are kept, readable by you
only) and stops there if the copy fails. It then records the current tags and restarts.

## Roll back

```sh
./deploy.sh rollback                                   # previous tags
./deploy.sh restore backups/sapik-...-v1.1.0.tar.gz    # if the bad version migrated the database
```

Migrations are not reverted automatically: restore the copy taken right before the bad deployment.

## Forgotten passwords

Sapik sends no email. When someone forgets their password, an administrator makes them a link from
**My account → Accounts** (key button) and sends it to them; it works once, for 48 hours (`auth.reset_hours`).
An administrator who forgot their own password gets a link from the server:

```sh
docker compose exec backend ./sapik-backend reset-password you@example.com
```

## Backups

Every night at 03:30 (`TZ`, Paris by default), the backend copies the database and the pictures to `data/backups/<date>`,
keeping the last 14 (`backup.*` in [backend/config/config.yaml](../backend/config/config.yaml)). These copies stay on the
same disk: also copy them elsewhere. To restore one, stop the stack, put its `sapik.db` and `uploads` back in `data`
(remove `sapik.db-wal` and `sapik.db-shm`), and start it again.
