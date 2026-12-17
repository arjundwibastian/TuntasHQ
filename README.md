# TuntasHQ

TuntasHQ accepts IT reports through a signed-in web form or the Meta WhatsApp bot. Each report contains a problem and its location. Reporters can submit and view shared ticket history. Admins can edit, resolve, and delete tickets in the admin portal and manage reporter accounts through the API or Postman.

## Architecture

| Path | Responsibility |
| --- | --- |
| `backend/cmd/{server,migrate,adminsetup}` | Server wiring, explicit SQL migrations, one-time admin provisioning |
| `backend/internal/{domain,usecase}` | Entities, business rules, and consumer-owned repository and provider interfaces |
| `backend/internal/{handler,dto,middleware,transport/http}` | HTTP request validation, authentication, routing, and response mapping |
| `backend/internal/{repository/db,infrastructure,worker}` | pgx persistence and transactions, connection pooling, Meta adapter, and background work |
| `backend/migrations` | Versioned PostgreSQL schema and checksum ledger |
| `frontend/src` | Reporter web form, shared ticket history, and admin ticket management |
| `frontend/tests` | Frontend unit tests and Chromium-to-Go test harness |
| `postman` | Admin, portal, and webhook verification requests |

Intake and expiration acquire the same reporter lock and compare the PostgreSQL clock to the durable deadline. Ticket and outgoing acknowledgment are committed together. Ticket row locks serialize resolution, and PostgreSQL protects the final action. The dispatched-message lease distinguishes safe-to-retry claims from interrupted provider sends that may already have been accepted. See the [PRD](TuntasHQ-PRD.md) and [technical design](TuntasHQ-TECHNICAL-DESIGN.md).

## Local setup in PowerShell

Install Go 1.26+, Node.js 24, and Docker Compose or PostgreSQL 17+. The rebuild Compose file uses host port `55446`, the `tuntashq-rebuild` project, and a separate volume. For local PostgreSQL without Docker, create `tuntashq_rebuild_dev`, `tuntashq_rebuild_test`, and `tuntashq_rebuild_browser_test`, then edit the URL examples for that instance.

From the repository root:

```powershell
Set-Location 'C:\Users\arjun\Pictures\project\BeresOps'
docker compose -f compose.rebuild.yaml up -d --wait
npm ci --prefix frontend
Set-Location backend
if (!(Test-Path .env)) { Copy-Item .env.example .env }
notepad .env
```

In `backend/.env` set `ADMIN_PASSWORD` to your local password of at least 12 characters. Meta settings are optional for web reporting. Incomplete or invalid Meta settings disable the bot and log a warning. Check that `DATABASE_URL` targets `tuntashq_rebuild_dev`. From `backend`:

```powershell
go mod download
go run ./cmd/migrate
go run ./cmd/adminsetup
go run ./cmd/server
```

Run `adminsetup` once per database. It refuses to replace an existing administrator. Open a second terminal:

```powershell
Set-Location 'C:\Users\arjun\Pictures\project\BeresOps'
npm run dev --prefix frontend
```

Open [the reporter portal](http://localhost:5173). In Postman, import `postman/TuntasHQ.postman_collection.json` and the local environment. Run **Admin login** and **Create reporter**. For a web-only account, omit `phone` from the reporter request. Sign in with the reporter's credentials and choose **Buat laporan**.

To manage reports, use [the admin portal](http://localhost:5173/admin) with the account created by `adminsetup`. Admin sign-in lasts until logout, expiry, or a page reload. Vite proxies both portals' API requests to `127.0.0.1:3000`. Use the hostname `localhost` so the reporter cookie and configured Origin match.

## API conventions

The [API contract](docs/api-contract.md) specifies routes and DTOs. Resources use `{"data": {...}}`, lists use `{"data": [], "meta": {...}}`, and errors use `{"error": {"code": "...", "message": "..."}}`. The portal list keeps counts and department options in `meta`. Successful logout and delete return an empty 204. Reporters can create tickets, and existing tickets are read-only to them. Admin login credentials and Meta secrets stay in local configuration or the deployment environment.

## Meta test sender

In `backend/.env` set the Meta app secret, verify token, **test sender** phone-number ID, access token, and a Graph API version available to your app. Restart Go, expose only `/webhooks/whatsapp` through your public HTTPS callback, and subscribe to messages. Use your unchanged personal WhatsApp account as a Meta test recipient and register its international phone number in TuntasHQ. The test number sends replies.

Run the live checks in [verification](docs/verification.md). Keep provider IDs and timestamps for evidence without retaining message bodies, credentials, or personal phone numbers in shared logs. The signed synthetic tests exercise provider-shaped inputs locally.

## Production routing

Build Go from `backend` with `go build -o bin/tuntashq.exe ./cmd/server` and build the frontend with `npm run build --prefix ../frontend`. Configure `NODE_ENV=production`, `PORTAL_ORIGIN=https://your-portal.example`, the intended PostgreSQL connection, and an HTTPS reverse proxy. Apply migrations explicitly before starting Go. Serve `frontend/dist`, including SPA fallback, and preserve the incoming Origin.

```nginx
root /absolute/deployment/frontend/dist;
location /api/ {
    proxy_set_header X-Real-IP $remote_addr;
    proxy_pass http://127.0.0.1:3000;
}
location = /webhooks/whatsapp {
    proxy_pass http://127.0.0.1:3000;
}
location / { try_files $uri $uri/ /index.html; }
```

Set `TRUSTED_PROXY_IP` to the proxy peer address if you want per-client rate limiting through that proxy. Keep Go and PostgreSQL bound privately and have the proxy overwrite `X-Real-IP`.

## Verification and recovery

See [verification](docs/verification.md) for commands and the execution record, including Chromium, PostgreSQL integration and race checks. Use a disposable `_test` database for automated tests. For database recovery, use `pg_dump --format=custom` against the intended demo database and `pg_restore --exit-on-error` into a separately created empty database. Compare reporter, ticket, and action counts and sample retained ticket IDs before calling the restore verified. Keep database exports private. Source recovery and database recovery are independent.
