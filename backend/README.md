**Frontend:** [frontend/](../frontend)

![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/Zapharaos/sapik/backend.yml) ![GitHub License](https://img.shields.io/github/license/Zapharaos/sapik)

# Sapik Backend

**Sapik** ("ça pique") shares travel expenses between friends, Tricount-style, with first-class multi-currency support. This is its REST API, written in Go and backed by SQLite.

## 🎯 What does it do?

- **Trips** with participants, categories, a main currency (balances) and an optional second currency (display)
- **Expenses** with a date, time and time-zone offset, one payer, several participants, a category, tags and attachments (pictures or PDFs)
- **Splits**: equal, by shares, by percentage or by exact amounts, always rounded to add up to the total
- **Two currencies per expense**:
  - type both amounts and the exchange rate is derived from them (`manual`)
  - type one amount and the other one is converted at the rate of the expense date and time
- **Balances** and the minimal set of reimbursements to settle them
- **Export** of a trip with [go-spit](https://github.com/Zapharaos/go-spit): an Excel workbook (expenses with both currencies and each one's share, balances, reimbursements) or a CSV of the expenses
- **Forgotten passwords**: an administrator makes a one-time link for the account (no email is sent); an administrator who forgot theirs runs `sapik-backend reset-password <email>`
- **Two-factor authentication** with an authenticator app (TOTP) and single-use recovery codes; `sapik-backend disable-2fa <email>` turns it off from the server
- **Single sign-on** with any OpenID Connect provider (authorization code + PKCE), set up in the app, with optional allowed and administrator groups
- **Administration**: open or close the sign-ups (by invitation, by SSO), manage the administrators, disable accounts, and an audit log
- **Budgets**: the group's, set by the owner and compared with the shared spending, and each participant's own, private, compared with what they consumed; in total and per category
- **History** of each trip and expense: who added, changed or deleted what, and the values before and after (entries about an expense are only shown to those who see it)
- **Backup and import**: a trip saved to a .zip (with or without its attachments) and imported back as a new trip, or a trip imported from the share link of a Tricount (through the API its app uses, which Tricount does not document)
- **Brands**: ~115 built-in merchants (Airbnb, 7-Eleven, GS25, Grab...) whose logo is fetched from free icon services (Google, DuckDuckGo) on first use and cached, plus custom brands with an uploaded logo

## 💱 Exchange rates

`GET /api/v1/rates?from=JPY&to=EUR&at=2026-10-10T20:00:00+09:00`

| Moment of the expense                         | Rate used                                                                     |
|-----------------------------------------------|-------------------------------------------------------------------------------|
| Within `rates.live_window` (3h) or in the future | Live rate ([Coinbase](https://api.coinbase.com/v2/exchange-rates)), cached per hour |
| Older, during an hour already cached          | That hourly rate (`hourly`)                                                   |
| Older                                         | Daily ECB reference rate ([Frankfurter](https://frankfurter.dev)), previous business day on weekends |
| Currency not quoted by the ECB (VND, ...)     | Daily rate from [fawazahmed0/currency-api](https://github.com/fawazahmed0/exchange-api) |

No API key is needed. Every rate is cached in the database.

## 🛠️ Technologies

- **Go 1.26**, **Chi** (router), **Viper** (configuration), **Zap** (logging)
- **go-spit** for Excel and CSV exports
- **SQLite** through [modernc.org/sqlite](https://modernc.org/sqlite) (pure Go, `CGO_ENABLED=0` friendly), embedded migrations
- **Docker**

## 🚀 Getting Started

```bash
git clone https://github.com/Zapharaos/sapik.git
cd sapik/backend
go mod download
cp .env.example .env
go run .
```

The API listens on `http://localhost:3000`. The database (`data/sapik.db`) and the pictures (`data/uploads`) are created on first start.

### Make

```bash
make build    # Build bin/sapik-backend
make run      # Run it
make test     # Run the tests
make docker-build docker-up
```

## 🌍 Deploying

Every push to `main` publishes the Docker images on GHCR; the server runs a pinned tag: see [deploy/README.md](../deploy/README.md).

Sign-up is by invitation: on the first start, the backend prints a link that creates the administrator account, who then invites the others. People can also join a single trip through the secret link of one of its participants, without an account.

## ⚙️ Configuration

Everything lives in [`config/config.yaml`](config/config.yaml) and can be overridden with `SAPIK_`-prefixed environment variables (`storage.database` → `SAPIK_STORAGE_DATABASE`). Set `APP_ENV=prod` to merge `config/config.prod.yaml` on top.

Two-factor authentication and SSO with a client secret need `SAPIK_AUTH_ENCRYPTION_KEY` (`openssl rand -base64 32`), in development too.

## 📚 API

| Method | Route                                                   | Description                         |
|--------|---------------------------------------------------------|-------------------------------------|
| GET    | `/health`                                               | Health check                        |
| GET, PUT | `/api/v1/auth/me`                                     | Who is signed in, rename            |
| GET    | `/api/v1/auth/config`                                   | How to sign in (identity provider)  |
| POST   | `/api/v1/auth/login`, `/login/2fa`, `/logout`           | Sign in (then with a code), sign out |
| GET    | `/api/v1/auth/sso/login`, `/sso/callback`               | Sign in with the identity provider  |
| POST/DELETE | `/api/v1/auth/sso/link`                            | Link, unlink the account and the provider |
| POST   | `/api/v1/auth/2fa/setup`, `/enable`, `/disable`, `/recovery-codes` | Two-factor authentication |
| GET, PUT | `/api/v1/admin/users[/{id}]`                          | Accounts: administrator, disabled   |
| POST, DELETE | `/api/v1/admin/users/{id}/reset`, `/2fa`          | Password link, turn off 2FA         |
| GET, PUT | `/api/v1/admin/settings[/signup\|/sso]`                | Sign-up and SSO settings            |
| GET    | `/api/v1/admin/audit?before&event&search`               | Audit log                           |
| GET    | `/api/v1/rates?from&to&at`                              | Exchange rate at a moment           |
| GET    | `/api/v1/trips`                                         | List trips                          |
| POST   | `/api/v1/trips`                                         | Create a trip (+ first participants, default categories) |
| GET/PUT/DELETE | `/api/v1/trips/{tripID}`                        | Read, update, delete a trip         |
| GET    | `/api/v1/trips/{tripID}/balances`                       | Balances and reimbursements         |
| GET    | `/api/v1/trips/{tripID}/export?format=xlsx|csv&lang=fr|en` | Export the trip (Excel or CSV)      |
| GET    | `/api/v1/trips/{tripID}/budget` | Group budget and mine, with what was spent |
| PUT    | `/api/v1/trips/{tripID}/budget/group` / `mine` | Set the group's budget (owner) or mine |
| GET    | `/api/v1/trips/{tripID}/activity?expense&before&limit` | History of the trip, most recent first |
| GET    | `/api/v1/trips/{tripID}/backup?files=true|false` | Sapik backup of the trip (.zip, owner) |
| POST   | `/api/v1/trips/import` | New trip from a Sapik backup (multipart `file`) |
| POST   | `/api/v1/trips/import/tricount` | New trip from a Tricount share link |
| POST   | `/api/v1/trips/{tripID}/archive`, `/duplicate`          | Archive / restore, duplicate a trip |
| POST, PUT/DELETE | `/api/v1/trips/{tripID}/participants[/{id}]`  | Manage participants                 |
| POST, PUT/DELETE | `/api/v1/trips/{tripID}/categories[/{id}]`    | Manage categories                   |
| GET/POST | `/api/v1/trips/{tripID}/expenses`                     | List, create expenses               |
| GET/PUT/DELETE | `/api/v1/trips/{tripID}/expenses/{expenseID}`   | Read, update, delete an expense     |
| POST   | `/api/v1/trips/{tripID}/expenses/{expenseID}/images`    | Upload pictures (multipart `files`) |
| GET/DELETE | `/api/v1/images/{imageID}`                          | Download, delete a picture          |
| GET/POST | `/api/v1/brands`                                      | List brands, add a custom one (multipart `name`, `aliases`, `logo`) |
| GET    | `/api/v1/brands/{key}/logo`                             | Brand logo (fetched once, then cached) |
| DELETE | `/api/v1/brands/{key}`                                  | Delete a custom brand               |

Handlers carry swag annotations, so `swag init` can generate an OpenAPI document.

## 📄 License

MIT
