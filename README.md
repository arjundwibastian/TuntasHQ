# TuntasHQ

Backend and reporter portal for the [approved PRD](TuntasHQ-PRD.md), [technical design](TuntasHQ-TECHNICAL-DESIGN.md), and [reporter-portal extension](docs/reporter-portal.md). The Go replacement uses `net/http`, PostgreSQL and `pgx/v5`; the existing React/TypeScript/Vite frontend is preserved. WhatsApp collects a problem and location; one admin manages accounts and tickets through Postman. Active reporters read ticket history across all departments, without internal actions.

**Migration status: partial.** Go unit/HTTP checks, build and password compatibility checks passed during implementation. PostgreSQL access restrictions blocked database parity and real browser-to-Go verification. Final results are in [the migration record](docs/go-migration-contract.md). Node remains the reference/rollback runtime until all acceptance gates pass. Do not run both workers against one application database.

## Setup

```powershell
npm ci
npm ci --prefix frontend
# First installation only; preserve an existing .env:
if (!(Test-Path .env)) { Copy-Item .env.example .env }
go mod download
docker compose up -d postgres
```

Edit `.env`: set your **Meta test sender** phone-number ID, app secret, access token, supported Graph version, and a random webhook verification token of at least 16 characters. Keep your personal WhatsApp unchanged; it is a test recipient/reporter, never the API sender. Set `ADMIN_USERNAME` and a unique `ADMIN_PASSWORD` of at least 12 characters. Use PostgreSQL 17+; an existing local installation also works by changing `DATABASE_URL`.

```powershell
go run ./cmd/migrate
# First installation only; never reset an existing admin:
go run ./cmd/adminsetup
go run ./cmd/api
```

Use Go 1.26+ (implementation checked with installed Go 1.27.3) and Node 24 for the frontend and migration comparison fixtures. All Go commands accept `-env-file .env`; OS environment values take precedence. Setup creates exactly one admin and refuses to reset an existing account. The server validates configuration and database readiness before listening on `127.0.0.1:3000`.

For compiled execution: `go build -o bin/tuntashq.exe ./cmd/api`, then `./bin/tuntashq.exe`. Ship the unchanged `src/db/migrations` directory with the deployment and run migrations explicitly. The Go migrator uses the existing checksums, ledger and advisory lock; there is no new schema or password reset. See [cutover and rollback](docs/go-migration-contract.md#cutover-and-rollback) before pointing Go at existing data.

The original Node commands (`npm run db:migrate`, `npm run admin:setup`, `npm run dev`, or `npm run build` then `npm start`) remain available during acceptance. Stop one runtime before starting the other. No public deployment or live cutover was performed.

## Reporter portal

Start the portal in a second terminal from this directory:

```powershell
npm ci --prefix frontend
npm run dev --prefix frontend
```

Open **http://localhost:5173**. Vite proxies `/api` to `http://127.0.0.1:3000`, preserving the browser Origin. Set `PORTAL_ORIGIN=http://localhost:5173` in the backend `.env`. Provision a reporter username/password through the protected Postman API before signing in. Existing reporters are preserved by migration `002_reporter_portal.sql`; the admin must explicitly provision credentials for each one. There is no shared/default password. See [portal account rules, API contract, production deployment, and verification](docs/reporter-portal.md).

## WhatsApp integration

Follow [the live verification runbook](docs/verification.md). Only `/webhooks/whatsapp` needs a public HTTPS tunnel. A Cloudflare Tunnel example is included there. Subscribe the Meta app to `messages`, complete GET challenge verification, and send from your Meta-allowed personal recipient. POST requests require HMAC-SHA256 over the exact raw bytes using your Meta app secret. The adapter admits only the configured sender endpoint. No media is fetched or stored.

**Current evidence:** the owner confirmed Meta's outbound test message reaches their phone. This implementation has not yet verified actual incoming webhook delivery, real captions/timestamp semantics, or an end-to-end WhatsApp report. Automated signed fixtures are simulated provider events. See [verification status](docs/verification.md) for actual check results and remaining gates.

## Postman

Import `postman/TuntasHQ.postman_collection.json` and `postman/local.postman_environment.json`. Set `username`, `password`, `reporterPhone`, `reporterUsername`, and `reporterPassword` locally. Run **Login**; its script saves the one-hour bearer token to the selected environment. Run **Create reporter**, which saves `reporterId`. Send a report through WhatsApp, then run **List tickets** to save `ticketId`. The collection includes reporter CRUD, ticket filtering/detail, ordinary actions, resolution, final corrections, and negative examples. `actionId` and `finalActionId` are saved by creation requests. Negative examples intentionally return 400/401/409. Do not run reporter deletion until the retention walkthrough. Never export an environment with live passwords or tokens.

The same collection targets Go with `baseUrl=http://localhost:3000`; endpoint paths and bearer authentication are unchanged. Reporter browser login uses its separate cookie and exact Origin/header, not the admin bearer token. See [Postman migration checks](docs/go-migration-contract.md#postman).

Responses use snake_case database field names; request bodies use the documented camelCase names. Status values are `open`, `in_progress`, `resolved`. Lists return `{ data, page, limit }`, with a maximum page size of 100. Phone input must include `+` and a country code; spaces, parentheses and hyphens are normalized. Department labels are independent reporter attributes. Errors use `{ error: { code, message } }` and may include invalid field paths.

## Structure and boundaries

| Path                                                    | Responsibility                                                                        |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `cmd/api`                                               | Startup/readiness, HTTP listener, worker ownership and graceful shutdown              |
| `cmd/migrate`, `cmd/adminsetup`                         | Explicit migration and single-admin commands                                          |
| `internal/app`                                          | Constructor injection and HTTP application composition; does not listen               |
| `internal/config`, `internal/database`                  | Validated configuration, redacted logs, explicit transactions and migration ledger    |
| `internal/auth`, `internal/reporters`                   | Separate admin sessions, reporter identities, provisioning and revocation             |
| `internal/portal`                                       | Cookie sessions, Origin checks, safe read-only ticket queries/DTOs                    |
| `internal/conversations`                                | Provider-independent transitions, locked deadline decisions and message applicability |
| `internal/tickets`                                      | Immutable ticket snapshots, action and resolution rules                               |
| `internal/outbox`, `internal/whatsapp`                  | Durable claims/recovery; signed provider adapter and bounded Meta HTTP client         |
| `internal/worker`                                       | Independent expiry/recovery and outgoing loops invoking application services          |
| `internal/fault`, `internal/httpx`, `internal/validate` | Stable errors, HTTP mapping and shared input validation                               |
| `src/db/migrations`                                     | Original SQL files, names and byte checksums, unchanged                               |
| `src`, `scripts/*.ts`                                   | Node reference runtime and migration comparison fixtures, retained pending acceptance |

Handlers validate/map HTTP; services own rules and transactions; repositories own parameterized SQL. Every participating repository receives the same `pgx.Tx`. No network call occurs in a database transaction. Incoming events are deduplicated durably. Reporter locks serialize incoming messages, reporter changes and timeout decisions; the database wall clock is read after locking. Ticket locks serialize actions and resolution. Constraints backstop active-session uniqueness, one ticket per session, final-action identity and resolved/final-action consistency.

Provider `messages[].timestamp` (Unix seconds) is the selected user-activity anchor, subject to live confirmation. The default future-skew ceiling is 60 seconds, configurable up to 120; there is no receipt-time fallback. Exact deadline ties expire. The ten-minute timeout is fixed in code and SQL. Distinct same-second messages follow admission order. Old events do not advance a draft. Reactions refresh live activity but never generate a reply loop. Caption commands are plain answers. Splitting a problem across two messages can make the second message the location; there is intentionally no semantic interpretation or third question.

## Checks

```powershell
# Create a separate disposable database; tests refuse a name that does not end in _test.
docker compose exec postgres createdb -U tuntashq tuntashq_test
npm run check:go
npm run test:integration:go
npm run test:password-parity
npm run test:contracts
npm run check --prefix frontend
# Starts its own Go/PG fixture and Vite; leave ports 3000 and 5173 free:
npm run test:browser:go
# Also retain original Node regression checks during migration:
npm run check
```

`TEST_DATABASE_URL` from `.env` is used only by tests and must name a disposable `_test` database. Go database and browser tests create/drop their own unique schemas. Wire comparisons create two additional unique `_test` databases, so that test role also needs `CREATEDB`. They never truncate the application database or call Meta. `npm run check:migration` runs the Go/database/password/contracts/frontend/browser gates in order and fails on a blocked prerequisite. A compilation-only integration check is not a database test pass.

The real browser runner requires installed Chrome/Edge/Chromium (`CHROME_PATH` overrides discovery) and drives the actual unchanged React app through Vite to Go and PostgreSQL. Existing mocked frontend browser tests remain separately available. Run `go test -race ./internal/...` and `go test -race -tags integration ./tests/integration` where CGO and a compatible C compiler are available. [Verification](docs/verification.md) distinguishes passed checks, blocked checks and live Meta work.

## Outgoing recovery and backup

Known rejected transient calls (429/5xx) receive up to five attempts with exponential delays. Retryable prompts must still match the current live question. Stale authorization/bindings and expired/replaced work are suppressed before dispatch. Messages older than the user-initiated 24-hour service window are suppressed; no proactive templates are added. Actual provider-window behavior remains a live verification item.

`accepted` means Meta returned a message ID, not that the phone received it. Delivery/read/failed callbacks update separate delivery fields. Transport timeouts and abandoned sending claims are `ambiguous` and are not blindly retried; inspect logs and `outgoing_messages`. After one minute, an abandoned dispatch is quarantined; a claim that had not reached dispatch is safely released for retry. Never reset ambiguous jobs without checking the phone/Meta evidence. A sent message cannot be recalled. Ticket acknowledgment failures never undo the saved ticket or generate a "not created" notice.

Export/restore instructions are in [verification.md](docs/verification.md). A backup command alone is not verified restoration. Back up real local data before operational changes. There is no automatic ticket cleanup, admin dashboard, media processing, AI, ticket deletion, or reopening.
