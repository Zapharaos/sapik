# Self-hosting Sapik

Prebuilt images are published on GHCR (GitHub Container Registry). Nothing is built on the server: it runs fixed tags.

| Image | Content |
|---|---|
| `ghcr.io/zapharaos/sapik-backend` | Backend (API); applies the database migrations of its version on start |
| `ghcr.io/zapharaos/sapik-frontend` | Web app (small Node server, port 4000), also forwards `/api` to the backend |

Tags: `vX.Y.Z` for releases, `sha-<commit>` for every commit on `main`. There is no `latest`: always pin a version.

## Install

Requirements: Docker with Compose v2, and a reverse proxy with HTTPS in front of the app.

```sh
git clone https://github.com/Zapharaos/sapik.git
cd sapik/deploy
cp .env.example .env && chmod 600 .env   # then fill in the public URL
openssl rand -base64 32                  # for SAPIK_AUTH_ENCRYPTION_KEY
./deploy.sh <version>
```

The app listens on `127.0.0.1:SAPIK_PORT` (default port `8080`): point your reverse proxy to it, or use an override (below).
The database, the pictures and the nightly backups live in `deploy/data`, readable only by the user of the container
(uid 1000) and root: copy them elsewhere with `sudo`.

### The first account

While there is no account, the backend prints a link to create the administrator account (`docker compose logs backend`).
Then invite people from **My account → Administration**.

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
      traefik.http.services.sapik.loadbalancer.server.port: "4000"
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
**My account → Administration** (menu of the account) and sends it to them; it works once, for 48 hours (`auth.reset_hours`).
An administrator who forgot their own password gets a link from the server:

```sh
docker compose exec backend ./sapik-backend reset-password you@example.com
```

## Two-factor authentication

Everyone can protect their password with an authenticator app from **My account**. It needs `SAPIK_AUTH_ENCRYPTION_KEY` in
`.env` (`openssl rand -base64 32`), then `docker compose up -d`. **Keep a copy of this key outside the server**: the backups
hold the secrets encrypted. If it is lost, people sign in with a recovery code, turn two-factor authentication off and
set it up again.

An administrator can turn it off for someone who lost their device, from **My account → Administration**. For an
administrator who lost theirs, from the server:

```sh
docker compose exec backend ./sapik-backend disable-2fa you@example.com
```

## Single sign-on (SSO)

Any OpenID Connect provider works (Authelia, Authentik, Keycloak, Tinyauth, Google...). In **My account → Administration → SSO**, copy the
redirect address (`<public URL>/api/v1/auth/sso/callback`) to the provider, then enter its issuer, client ID and secret.

- An existing account is never opened by its email alone: its owner links it from **My account**, after signing in with their password.
- People without an account are refused, unless **Sign-ups by SSO** is ticked: then whoever the provider accepts gets an
  account. With a public provider such as Google, that is anyone.
- Groups sent by the provider can restrict who signs in and decide who is an administrator.
- After changing the issuer, everyone links their account again from **My account**. Someone without a password first needs a
  password link from an administrator.
- Signing in with SSO does not ask for the Sapik two-factor code: protect the provider's account instead.

## Audit log

**My account → Administration → Audit log** lists sign-ins (failed ones too), changes to the security of accounts and
administration changes. It is kept a year (`auth.audit_days`), addresses and browsers a month.

## Backups

Every night at 03:30 (`TZ`, Paris by default), the backend copies the database and the pictures to `data/backups/<date>`,
keeping the last 14 (`backup.*` in [backend/config/config.yaml](../backend/config/config.yaml)). These copies stay on the
same disk: also copy them elsewhere. To restore one, stop the stack, put its `sapik.db` and `uploads` back in `data`
(remove `sapik.db-wal` and `sapik.db-shm`), and start it again.
