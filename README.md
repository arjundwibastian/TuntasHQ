# TuntasHQ

Backend and reporter portal for the [approved PRD](TuntasHQ-PRD.md), [technical design](TuntasHQ-TECHNICAL-DESIGN.md), and [reporter-portal extension](docs/reporter-portal.md). Node 24, TypeScript strict mode, Express 5, PostgreSQL and `pg`; React and Vite in `frontend/`. WhatsApp collects a problem and location; a single admin manages accounts and tickets through Postman. Active reporters sign in to read ticket history across all departments.

## Setup

```powershell
npm ci
Copy-Item .env.example .env
docker compose up -d postgres
```

Edit `.env`: set your **Meta test sender** phone-number ID, app secret, access token, supported Graph version, and a random webhook verification token of at least 16 characters. Keep your personal WhatsApp unchanged; it is a test recipient/reporter, never the API sender. Set `ADMIN_USERNAME` and a unique `ADMIN_PASSWORD` of at least 12 characters. Use PostgreSQL 17+; an existing local installation also works by changing `DATABASE_URL`.

```powershell
npm run db:migrate
npm run admin:setup
npm run dev
```

Setup creates exactly one admin and refuses to reset an existing account. Migration checksums prevent silent changes to applied SQL. The server validates configuration before listening. For compiled execution: `npm run build`, then `npm start`. Ship `src/db/migrations` with the compiled application; migrations run explicitly, never automatically on server start.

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

Responses use snake_case database field names; request bodies use the documented camelCase names. Status values are `open`, `in_progress`, `resolved`. Lists return `{ data, page, limit }`, with a maximum page size of 100. Phone input must include `+` and a country code; spaces, parentheses and hyphens are normalized. Department labels are independent reporter attributes. Errors use `{ error: { code, message } }` and may include invalid field paths.

## Structure and boundaries

| Path                        | Responsibility                                                                                 |
| --------------------------- | ---------------------------------------------------------------------------------------------- |
| `src/app.ts`                | Explicit dependency composition and Express construction; no listening or worker startup       |
| `src/server.ts`             | Validated startup, database readiness, HTTP server, worker, graceful shutdown                  |
| `src/config`, `src/db`      | Environment validation, one-client transaction helper, checksum migrations                     |
| `src/modules/auth`          | Scrypt password hashing, hashed opaque sessions, authentication and login limits               |
| `src/modules/reporters`     | Reporter authorization identity, CRUD, phone binding changes and revocation                    |
| `src/modules/conversations` | Provider-independent state transitions, deadlines, expiration and draft failure handling       |
| `src/modules/tickets`       | Submission persistence, original snapshots, actions and resolution transactions                |
| `src/modules/whatsapp`      | Signature/payload adapter, Meta text client, durable outgoing intents and applicability checks |
| `src/workers`               | One-second database polling; invokes the same conversation/outbox services                     |
| `src/shared`                | Structured redacted logs, stable HTTP errors and genuinely shared validation                   |

Routes wire middleware; controllers validate/map HTTP; services own rules and transactions; repositories own parameterized SQL. Every transaction receives one `pg` client. No network call occurs in a database transaction. Incoming events are deduplicated durably. Reporter locks serialize incoming messages, reporter changes and timeout decisions; the database wall clock is read after locking. Ticket locks serialize actions and resolution. Constraints backstop active-session uniqueness, one ticket per session, final-action identity and resolved/final-action consistency.

Provider `messages[].timestamp` (Unix seconds) is the selected user-activity anchor, subject to live confirmation. The default future-skew ceiling is 60 seconds, configurable up to 120; there is no receipt-time fallback. Exact deadline ties expire. The ten-minute timeout is fixed in code and SQL. Distinct same-second messages follow admission order. Old events do not advance a draft. Reactions refresh live activity but never generate a reply loop. Caption commands are plain answers. Splitting a problem across two messages can make the second message the location; there is intentionally no semantic interpretation or third question.

## Checks

```powershell
npm run format:check
npm run lint
npm run typecheck
npm test
# Create a separate disposable database; tests refuse a name that does not end in _test.
docker compose exec postgres createdb -U tuntashq tuntashq_test
npm run test:integration
npm run build
```

`TEST_DATABASE_URL` from `.env` is used only by integration tests. Each test creates and drops a unique schema; it does not truncate your application schema. The test role needs schema-creation permission. `npm run check` runs all checks and fails if PostgreSQL integration tests cannot run. Tests use real concurrent `pg` connections for arbitration and rollback; synthetic WhatsApp payloads never contact Meta.

## Outgoing recovery and backup

Known rejected transient calls (429/5xx) receive up to five attempts with exponential delays. Retryable prompts must still match the current live question. Stale authorization/bindings and expired/replaced work are suppressed before dispatch. Messages older than the user-initiated 24-hour service window are suppressed; no proactive templates are added. Actual provider-window behavior remains a live verification item.

`accepted` means Meta returned a message ID, not that the phone received it. Delivery/read/failed callbacks update separate delivery fields. Transport timeouts and abandoned sending claims are `ambiguous` and are not blindly retried; inspect logs and `outgoing_messages`. After one minute, an abandoned dispatch is quarantined; a claim that had not reached dispatch is safely released for retry. Never reset ambiguous jobs without checking the phone/Meta evidence. A sent message cannot be recalled. Ticket acknowledgment failures never undo the saved ticket or generate a "not created" notice.

Export/restore instructions are in [verification.md](docs/verification.md). A backup command alone is not verified restoration. Back up real local data before operational changes. There is no automatic ticket cleanup, admin dashboard, media processing, AI, ticket deletion, or reopening.
