# Go migration contract and checklist

> Historical record. Superseded by the clean rebuild in PRD v0.26. See [the current API contract](api-contract.md) and [README](../README.md).

Baseline checkout: `8af57ae95006cb4ad9cc1f78a1a220c81127fe49`.
Pre-existing edits to PRD v0.25/design v0.2 and the untracked rewrite/archive documents are preserved.

Folder reorganization on 21 November 2026: all backend code, manifests, environment configuration, SQL, tests and scripts now live under `backend/`. Commands below run there unless explicitly stated otherwise. `frontend/`, `postman/`, `docs/` and `compose.yaml` remain at the repository root. The Go API needs no Node dependencies; `backend/node_modules` supports the retained Node reference and migration tooling only.

- [x] Read rewrite prompt, PRD, technical design, portal extension, README and verification; inspect existing implementation/consumers.
- [x] Record contracts and baseline checks.
- [x] Implement Go backend alongside Node reference, preserving frontend application sources and original SQL bytes.
- [x] Pass final Go formatting/unit/HTTP/build/vet/module checks and both password compatibility directions.
- [ ] Pass PostgreSQL behavior and cross-runtime HTTP/data contracts.
- [ ] Verify actual unchanged React frontend against Go in a real browser.
- [x] Add Go commands, CI gates and setup/cutover documentation.
- [ ] Retire obsolete Node runtime/dependencies only after all parity gates pass.

## Contracts

| Area           | Required parity                                                                                                                                                                                                                                                                                                |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Admin          | POST `/api/auth/login`: `{username,password}` to `{token,expiresAt}`; opaque 64 lowercase hex bearer, SHA-256 digest, one hour; admin-only `/api/reporters`, `/api/tickets` and action/resolve mutations                                                                                                       |
| Reporters      | CamelCase input; snake_case explicit output including nullable username but no password hash; phone normalization, unique normalized username; deliberate legacy provisioning; transactional credential/deactivation revocation and history retention                                                          |
| Portal         | POST `/api/portal/auth/login`, GET `/auth/me`, POST `/auth/logout`, GET `/tickets`, GET `/tickets/:id`; separate cookie identity; cross-department read-only history                                                                                                                                           |
| Browser cookie | `tuntashq_reporter`; HttpOnly, Path=/api/portal, SameSite=Strict, no Domain, Max-Age=3600; Secure only in production; matching expiry/clear attributes; mutation Origin exact `PORTAL_ORIGIN` plus `X-TuntasHQ-Request: 1`                                                                                     |
| Account DTO    | Exactly `{id,username,department_name}`; token never JSON                                                                                                                                                                                                                                                      |
| Ticket DTO     | Exactly `id,reference,department_name,problem,location,status,created_at,updated_at,resolved_at`; no actions or internal IDs; UTC ISO timestamps with three fractional digits, nullable resolved_at                                                                                                            |
| Portal list    | `{data,total,departments,page,limit}`; empty lists `[]`; integer pagination page=1, limit=20, max 100; frontend requests 12; strict query keys q/status/department/page/limit; literal LIKE escaping; descending created_at/id; read-only repeatable-read snapshot including unfiltered historical departments |
| Errors         | `{error:{code,message,fields?}}`; 400 validation, 401 authentication, 403 Origin, 404 missing, 409 integrity/lifecycle; login generic denial; empty logout 204                                                                                                                                                 |
| Passwords      | `scrypt$32768$8$1$<32 hex salt>$<128 hex key>`; salt is the hex **text bytes**, key length 64; constant-time compare; existing hashes and active sessions survive cutover                                                                                                                                      |
| Migrations     | Original files 001 and 002 in `backend/migrations` are byte-for-byte unchanged; additive delivery receipt migration 003; shared ordered ledger and advisory xact lock 74810321                                                                                                                                 |
| Workers        | Same reporter→session lock order; database wall clock after lock; 600s provider-time inactivity anchor; unique incoming IDs; same transactional ticket/outbox and revision guards; independent expiry and sequential outgoing loops                                                                            |
| Frontend       | Preserve frontend sources/config/lockfile; same-origin credentials/header; Vite 5173 proxies to Go 3000; default exact origin `http://localhost:5173`                                                                                                                                                          |

SQL SHA-256 baseline:

- `001_initial.sql`: `acb10ad08887bc27709d698048c524536abb9edd1fa6d97ea947b668a764459a`
- `002_reporter_portal.sql`: `37a4ca05f817d6cda508160d1058a2e23e925e7b07b0af3d5335a391220f3248`

Baseline on 19 November 2026: Node 24.16.0; Go 1.27.3. Backend format/lint/typecheck/17 tests/build passed; frontend full check/5 tests/build passed (pre-existing npm and bundler warnings). PostgreSQL 34 tests stopped during setup: `connect EACCES 127.0.0.1:55439`. Docker Desktop named pipe absent. No real Meta result is inferred.

## Implementation and acceptance status

The replacement covers admin setup/authentication, reporter administration, portal cookies and safe history queries, ticket/actions, persistent conversations, signed webhook admission, Meta transport, transactional outbox/recovery and independent worker loops. `internal/app` composes dependencies; `cmd/api` owns listening and shutdown. The `outbox` package separates persistence/dispatch from the provider adapter and conversation applicability rules, avoiding import cycles. HTTP/provider types stay outside application services. Transactions explicitly pass one `pgx.Tx`; external sends occur after commit.

No frontend application source/configuration/lockfile changes were necessary. Files under `frontend/tests` drive the existing application. Migration 003 buffers early delivery callbacks and serializes reconciliation for a provider message ID. Both updated runtimes share this migration. `.gitattributes` prevents checkout newline conversion of checksum-protected SQL. The existing Postman requests and Node reference coverage are retained.

**Partial: do not cut over yet.** Go checks and both password compatibility directions passed during implementation. Real database tests compile but failed fixture setup due denied localhost connections. Node/Go HTTP comparison and the actual browser runner were attempted and failed PostgreSQL fixture setup. A native PostgreSQL 18.4 test cluster was initialized separately under ignored `.test-data/go-postgres`, connection returned Windows socket error 10013, and that cluster was stopped. Docker Desktop's pipe was absent. Race detection was attempted; the installed Windows toolchain lacks enabled CGO/a C compiler. No actual browser-to-Go, locking/data parity or live Meta success is asserted. See [verification record](verification.md#go-migration-execution-record).

## Commands

Run from `backend/` with Go 1.26+, Node 24, installed Chromium and reachable PostgreSQL. Go loads `backend/.env` itself; existing OS environment values win. Never overwrite a configured `.env`. Start the shared database with `docker compose up -d postgres` from the repository root; its Compose project and volume setup are unchanged.

```powershell
go mod download
npm ci
npm ci --prefix ../frontend
if (!(Test-Path .env)) { Copy-Item .env.example .env }
# Edit .env locally with database, Meta TEST sender, Origin and setup values.
go run ./cmd/migrate
# Fresh installation only:
go run ./cmd/adminsetup
go run ./cmd/api
# In a second terminal from the repository root:
npm run dev --prefix frontend
```

Open `http://localhost:5173`; keep `PORTAL_ORIGIN=http://localhost:5173`, backend port 3000 and the existing Vite proxy. The browser uses the reporter cookie; Postman uses the separate admin bearer. For an already migrated database, Go validates the existing ledger rather than recreating accounts. Do not run admin setup against an existing admin.

Set `TEST_DATABASE_URL` to a disposable `_test` database, then:

```powershell
npm run check:go
npm run test:integration:go
npm run test:password-parity
npm run test:contracts
npm run test:cutover
npm run check --prefix ../frontend
npm run test:browser:go
# Existing Node regression suite:
npm run check
# With supported CGO/C compiler:
go test -race ./internal/...
go test -race -tags integration -count=1 ./tests/integration
```

`check:go` includes formatting, vet, unit/HTTP tests, integration **compilation**, build and module verification. It deliberately does not report compilation as a PostgreSQL pass. `check:migration` combines the new acceptance commands and stops on failure. Each Go integration test owns a generated schema. The wire comparison creates two generated databases with the same fixtures under separate runtimes; its test role needs `CREATEDB`. It compares statuses, JSON keys/types/nulls, timestamp format and cookie attributes, normalizing independently generated IDs/timestamp values. Both runtimes' workers/Meta dispatch are disabled in those fixtures. The browser suite starts Vite and an isolated Go fixture with real HTTP handlers and PostgreSQL, no portal-response interception; ports 3000/5173 must be free. Set `CHROME_PATH` if Chromium is not discovered. Ignored browser artifacts are under `backend/.test-data/go-browser`.

## Postman

Import `postman/TuntasHQ.postman_collection.json` and `postman/local.postman_environment.json`; set `baseUrl=http://localhost:3000` and private credentials locally. Start only Go for this walkthrough. Run Login, reporter create/get/update, list/detail, ordinary action create/edit/delete, resolve, final correction, repeated-resolution conflict and final-delete rejection. Do not modify original problem/location. Provision an existing reporter deliberately with username/password; then sign in through the browser using that reporter. Deactivate/change credentials through Postman and verify the already-open portal loses access. A temporary reporter deletion must preserve its ticket/action history. Negative requests are intentionally non-2xx. Never export passwords or raw session tokens. Real report creation still uses Meta's test number; synthetic tests do not establish real delivery.

## Cutover and rollback

1. Pass the database, Node/Go wire, existing frontend and real browser gates on disposable fixtures. Complete the live Meta runbook separately. Record evidence before changing the selected runtime. Keep the current frontend/API URLs.
2. Back up the application database and verify restoration into a separate database. Preserve all original SQL migration bytes and the ledger. Record the pre-cutover revision and keep its runnable Node artifact/dependencies. No reset, reseed, token conversion or destructive migration is required.
3. Stop Node gracefully and wait for its HTTP server and worker to exit. Keep the public webhook briefly paused/retrying during the transition. Never start Go's worker until the Node process is fully stopped. Do not run two workers on the live outbox.
4. Run `go run ./cmd/migrate` against the same database/configuration to validate migration checksums. Do not run admin setup. Start exactly one `go run ./cmd/api` (or the built binary) and verify health, existing admin/reporter sessions, ticket history and restored drafts. Startup expiration/recovery reads the existing database state. Safe abandoned `claimed` jobs are released after a minute; `sending` jobs become ambiguous and must not be blindly retried.
5. Resume webhook traffic. Confirm a test report, deduplication, acknowledgment and actual idle timeout using Meta's test sender while leaving the personal WhatsApp account unchanged. Keep private data/secrets out of evidence. Already submitted tickets must not be recreated.
6. To roll back: pause ingress, stop Go gracefully and wait for its worker to exit, then start the retained Node artifact against the same database and environment. Keep additive migration 003 in place. Use the updated Node artifact to continue delivery receipt reconciliation. Do not restore an old backup over new tickets or clear sessions/outbox. Inspect ambiguous sends before manual intervention. Recheck health, sessions, retained tickets and pending work; resume ingress only with one active runtime.

After all gates and cutover acceptance, retire obsolete Node backend source/dependencies in a separate reviewed change, retaining frontend tooling, unchanged SQL, useful parity fixtures and the rollback artifact. Runtime retirement and a live cutover have not been performed by this migration attempt.
