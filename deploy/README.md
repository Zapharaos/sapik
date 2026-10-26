# Deploying Sapik

Three containers, started by `docker-compose.yml`:

- **caddy**: the only one reachable from outside (ports 80 and 443). It gets and renews the HTTPS
  certificate, adds the security headers, sends `/api` to the backend and the rest to the app.
- **backend**: the API, with the SQLite database and the uploaded files in `./data`.
- **ui**: the app's static files.

## First install

On the server, with Docker installed and a DNS record of your domain pointing to it:

```bash
mkdir -p ~/sapik && cd ~/sapik
git clone https://github.com/Zapharaos/sapik-backend.git
git clone https://github.com/Zapharaos/sapik-ui.git
cd sapik-backend/deploy
cp .env.example .env    # then set SAPIK_DOMAIN and ACME_EMAIL
docker compose up -d --build
```

Allow ports 80 and 443 in the firewall (80 is needed for the certificate).

### Bringing your existing data

Before the first start, copy your local `sapik-backend/data` folder (`sapik.db`, `uploads`, `brands`)
to `~/sapik/sapik-backend/deploy/data` on the server, with the local backend stopped. For example:

```bash
scp -r data/ you@server:~/sapik/sapik-backend/deploy/
```

### The first account

While there is no account, the backend prints a link to create the administrator account:

```bash
docker compose logs backend | grep "No account yet"
```

Open it: this first account is the administrator and takes over the trips created before accounts.
Then invite people from **My account → Invitations**.

## Updating

```bash
cd ~/sapik/sapik-backend && git pull
cd ../sapik-ui && git pull
cd ../sapik-backend/deploy && docker compose up -d --build
```

Database migrations run by themselves when the backend starts.

## Backups

Every night at 03:30 (server time zone `TZ`), the backend copies the database and the uploaded
files to `deploy/data/backups/<date>`, keeping the last 14 (`backup.*` in `config/config.yaml`,
or `SAPIK_BACKUP_*` variables).

These copies stay on the same disk: also copy them elsewhere now and then, e.g. from your computer:

```bash
rsync -a you@server:~/sapik/sapik-backend/deploy/data/backups/ ./sapik-backups/
```

To restore one, stop the backend, put the backup's `sapik.db` and `uploads` back in `deploy/data`,
and start it again.
