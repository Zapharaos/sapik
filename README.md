<div align="center">

# Sapik

**Share travel expenses with friends, in every currency you spend.**

Self-hosted, multi-currency, and installable on your phone. An open-source alternative to Tricount.

[![Backend](https://github.com/Zapharaos/sapik/actions/workflows/backend.yml/badge.svg)](https://github.com/Zapharaos/sapik/actions/workflows/backend.yml)
[![Frontend](https://github.com/Zapharaos/sapik/actions/workflows/frontend.yml/badge.svg)](https://github.com/Zapharaos/sapik/actions/workflows/frontend.yml)
[![License](https://img.shields.io/github/license/Zapharaos/sapik)](LICENSE)

[Self-hosting](#self-hosting) · [Development](#development) · [API](backend/README.md#-api)

<img src=".github/landing.webp" width="800" alt="The home page of Sapik: “Travel money, minus the sting.”">

</div>

## Features

**Expenses**
- **Two currencies per expense**: type one amount and it is converted at the rate of the expense's date and time, or type both and the rate is derived. No API key needed.
- **Flexible splits**: equal, by shares, by percentage or by exact amounts, always adding up to the total
- **Balances** with the fewest reimbursements needed to settle up
- **Details**: categories, tags, payment methods, brand logos, and receipts as pictures or PDFs
- **Budgets** for the group and for yourself, in total and per category
- **Stats** by category, day and person, and a **history** of who changed what

**Sharing**
- **Sign-up by invitation**: you choose who gets an account
- **No account needed to join a trip**: send each participant their secret link
- **Private expenses**: what you pay only for yourself is visible only to you once you have an account; without one, to anyone holding your link

**Accounts and security**
- **Two-factor authentication** with an authenticator app, and recovery codes
- **Single sign-on** with an OpenID Connect provider (Authelia, Authentik, Keycloak...), set up in the app
- **Administration**: manage accounts, and open or close sign-ups by invitation and by SSO
- **Audit log** of sign-ins and administrator actions

**Your data**
- **Import** a trip from a Tricount share link
- **Export** to Excel or CSV, or back up a whole trip to a file you can import again
- **Automatic backups**: every night, the server saves a copy of all trips, accounts and receipts, and keeps the last 14

## Self-hosting

You need Docker with Compose v2, and a reverse proxy with HTTPS.

```sh
git clone https://github.com/Zapharaos/sapik.git
cd sapik/deploy
cp .env.example .env && chmod 600 .env   # then set SAPIK_PUBLIC_URL and SAPIK_AUTH_ENCRYPTION_KEY
./deploy.sh <version>                    # a tag from the releases, e.g. v1.0.0-rc.3
docker compose logs backend              # shows the link that creates the administrator account
```

The app listens on `127.0.0.1:8080`: point your reverse proxy to it. The [deployment guide](deploy/README.md) covers two-factor authentication, SSO, updates, rollbacks and backups.

## Development

You need Go 1.26 and Node.js 22. Start the API:

```sh
cd backend
go run .
```

Then the app, in another terminal:

```sh
cd frontend
npm install
npm start
```

Open the link the backend prints on its first start to create your account; after that, the app is on `http://localhost:4200`.

To try two-factor authentication or SSO with a client secret, start the API with `SAPIK_AUTH_ENCRYPTION_KEY` set to a key made with `openssl rand -base64 32`. Reuse the same key each time: the stored secrets cannot be read with another one.

## Repository

| Folder | Content |
| --- | --- |
| [backend/](backend/README.md) | REST API: Go, Chi, SQLite |
| [frontend/](frontend/README.md) | Web app (PWA): Angular, PrimeNG, Tailwind CSS |
| [deploy/](deploy/README.md) | Docker Compose stack and `deploy.sh` |

## License

[MIT](LICENSE)
