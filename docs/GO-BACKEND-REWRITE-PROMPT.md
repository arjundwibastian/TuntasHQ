# Agent prompt: Go backend rewrite with frontend compatibility

> Historical record. Superseded by the clean rebuild in PRD v0.26. See [the current API contract](api-contract.md) and [README](../README.md).

Copy the prompt below into a coding agent opened in this repository.

```text
Rewrite the complete TuntasHQ backend from Node.js/TypeScript to Go while keeping the existing React/TypeScript/Vite frontend connected and functional.

WORKSPACE AND SOURCES OF TRUTH

Workspace: C:\Users\arjun\Pictures\project\BeresOps

Read these files completely before implementation:
- TuntasHQ-PRD.md (v0.25 Go migration amendment)
- TuntasHQ-TECHNICAL-DESIGN.md (v0.2)
- docs/reporter-portal.md
- README.md and docs/verification.md
- Applicable AGENTS.md instructions

Inspect the current routes, schemas, services, SQL migrations, worker logic, Postman collection, tests, and frontend API consumers. The repository already has a backend and a working-source reporter portal. This is a language migration of the existing behavior, not a greenfield backend or frontend redesign. Documentation of past verification may be stale; run current checks.

The PRD defines product requirements. The technical design defines target implementation defaults. The portal extension and current frontend/backend contracts define compatibility details omitted from the original backend-only PRD. Preserve the existing cross-department read-only portal behavior; do not invent a different authorization model.

First inspect git status and preserve unrelated changes. Create a concise migration checklist and a contract inventory in docs/go-migration-contract.md, then execute the work. Do not stop after planning or scaffolding. Resolve routine implementation choices yourself. Ask only when a material contradiction cannot be safely resolved from the repository and approved requirements; continue independent work if external configuration is missing.

TARGET STACK AND CLEAN STRUCTURE

Use Go, standard-library net/http, PostgreSQL, and pgx/v5 with pgxpool. Keep the frontend on React/TypeScript/Vite and retain its Node/npm tooling.

Use a modular monolith, with a structure similar to:

cmd/
  api/
  migrate/
  adminsetup/
internal/
  config/
  database/
  auth/
  reporters/
  portal/
  conversations/
  tickets/
  whatsapp/
  worker/
frontend/              existing application, preserved
postman/               existing collection, kept compatible
docs/

Select compatible module versions after inspecting the installed Go toolchain; do not invent an unsupported go.mod version. Preserve the original SQL migration files in their current location or copy/embed them without changing any bytes, names, or checksums.

Within feature packages, separate HTTP handling, business services, persistence, validation, and response DTOs where those responsibilities exist. Do not generate empty layers or generic base repositories. Business rules belong in services; SQL belongs in repositories; HTTP/provider types must not become dependencies of business logic. Use constructor injection and small interfaces owned by consumers only when they serve a real boundary or testing need.

Use idiomatic Go: explicit error propagation, meaningful errors.Is/errors.As handling, request contexts, bounded network/database calls, clear goroutine ownership, graceful cancellation/shutdown, parameterized SQL, structured redacted logging, and focused functions. Do not mechanically translate TypeScript classes, hide dependencies in globals, or add speculative abstractions/microservices.

FRONTEND COMPATIBILITY IS AN ACCEPTANCE REQUIREMENT

Inspect frontend/src/api/client.ts, frontend/src/auth/AuthProvider.tsx, frontend/src/tickets/types.ts, frontend/vite.config.ts, src/modules/portal/*, and tests/integration/portal.test.ts before defining Go handlers.

Preserve all five portal endpoints:
- POST /api/portal/auth/login
- GET /api/portal/auth/me
- POST /api/portal/auth/logout
- GET /api/portal/tickets
- GET /api/portal/tickets/:id

Preserve methods, query/body validation, JSON keys/types/nullability, HTTP statuses, error envelope, cookies, and the current security/access behavior. Go's exported field names or default database serialization must not change the wire contract.

The frontend calls /api/portal with same-origin credentials and X-TuntasHQ-Request: 1. Preserve the HttpOnly cookie named tuntashq_reporter, its /api/portal path, SameSite Strict, production Secure behavior, no Domain attribute, one-hour expiry, and matching clear-cookie behavior. Login/logout require the exact configured Origin and header. Keep logout idempotent and return an empty 204.

Do not replace reporter cookies with admin bearer tokens, expose tokens in JSON, use local/session storage for tokens, disable Origin checks, or add wildcard credentialed CORS. Admin Postman bearer authentication must remain separate from reporter browser authentication.

Login and auth/me return { id, username, department_name }. Ticket lists return { data, total, departments, page, limit }. Preserve the exact safe ticket-field allowlist, lowercase open/in_progress/resolved strings, UTC ISO timestamp strings, resolved_at null, empty arrays as [], sorting, pagination defaults/limits, literal search escaping, combined filters, and historical department filter options. Preserve the repeatable-read list/count/options snapshot. Reporters can read tickets across all departments, including historical tickets with deleted reporters; internal admin fields and actions must not leak into portal responses.

Keep the backend's compatible default port 3000, Vite proxy target http://127.0.0.1:3000, and PORTAL_ORIGIN=http://localhost:5173. Preserve existing environment names or provide backward-compatible aliases, including the current NODE_ENV-dependent production cookie behavior.

Prefer zero frontend source changes. If a minimal connection/configuration adjustment is genuinely necessary, explain it and verify it. Do not redesign pages, alter frontend business behavior, or weaken frontend tests to accommodate backend differences.

DATABASE, AUTHENTICATION, AND EXISTING-USER COMPATIBILITY

Preserve the current database/schema, migration ledger names/checksums/order/advisory lock, IDs, relations, department snapshots, session/token records, incoming provider IDs, reporting drafts, and pending outbox work. Never reset a database, delete Docker volumes, rewrite applied migrations, or reseed/reset credentials to make tests pass. Use additive backward-compatible migrations only if justified.

Existing admin and reporter passwords must continue to authenticate. Inspect src/modules/auth/password.ts. Preserve its scrypt$N$r$p$salt$digest encoding, N=32768/r=8/p=1, 64-byte derived key, and the fact that the hex salt is passed as text bytes rather than decoded into raw salt bytes. Implement verification with Go's scrypt and constant-time comparison. Add cross-runtime known-answer tests generated from the original Node implementation. Do not silently switch to bcrypt or require password resets.

Preserve opaque 32-byte tokens represented as 64 lowercase hex characters, SHA-256 token digests, one-hour expiry, admin/reporter session separation, reporter username normalization/provisioning, and session revocation on credential changes/deactivation. Existing unprovisioned reporters remain intact. Preserve login/deactivation race protection. Existing sessions should work across cutover until their normal expiry/revocation.

Preserve physical reporter deletion without cascading tickets/actions; historical department snapshots and nullable reporter relationships must remain queryable. Changing a phone number cancels the active draft and its pending messages but keeps user identity and submitted ticket history.

WHATSAPP, WORKERS, AND BUSINESS INVARIANTS

Port the complete backend: admin authentication/setup, reporter administration, reporter portal, ticket/actions, migrations, health endpoint, webhook verification/ingestion, Meta client, outbox, and expiration/recovery workers. Preserve all existing endpoints and observable HTTP contracts used by Postman as well as the frontend.

Preserve raw-body signature verification, webhook challenge handling, sender authorization, captions without media downloads, duplicate-event handling, timestamp validation, the ten-minute latest-user-message deadline, cancellation, and the deterministic message-versus-timeout rule. Keep Meta access/verification/app-secret configuration and the personal-WhatsApp constraint unchanged.

Use one pgx.Tx for each atomic operation and pass it through participating repositories. Preserve the database lock order, time check after lock acquisition, uniqueness constraints, one-active-draft/one-ticket-per-session rules, stale-work guards, and transactional outbox. Do not make external HTTP calls while holding transaction locks. Stopping a Go timer alone is not a concurrency solution.

Keep every ticket/action rule from the PRD: automatic first progress action, direct resolution allowed, required new final action, no duplicate resolution, immutable original problem/location, no new actions after resolution, protected nonblank/nondeletable final entry, and ordinary action deletion without status reversal.

EXECUTION AND CUTOVER

1. Capture baseline contracts and run existing checks; report pre-existing failures honestly. Use equivalent disposable fixtures to compare old and new behavior without touching real data.
2. Implement the Go backend alongside existing source so the old implementation remains a reference/rollback path during migration. Use separate databases for comparisons; do not dispatch one live outbox from both runtimes.
3. Port/replace implementation-coupled backend tests with meaningful Go HTTP/database tests. Preserve externally useful SQL, Postman, and frontend tests. Do not delete coverage to make the rewrite green.
4. Prove data/auth/API parity and run the existing frontend against the actual Go server.
5. Update runtime/setup/migration commands, .env.example, README, portal/verification docs, Postman instructions, and CI. CI needs Go for the backend and Node/npm for the frontend. After successful parity, retire obsolete Node backend runtime code/dependencies while preserving frontend tooling, migration SQL, useful fixtures, and a documented rollback route. Do not git reset/clean or discard unrelated files.

VERIFICATION REQUIRED

- gofmt, go vet, Go tests, go build, and race detection where the installed platform/toolchain supports it.
- Real PostgreSQL integration tests for transactions, locks, duplicate events, timeout boundaries/restart, resolution races, reporter deletion, and portal authorization/provisioning/revocation.
- Contract tests covering frontend and Postman paths, old hash verification, existing tokens/sessions, migration compatibility, response fields/types/nulls, validation errors, and cookie/origin behavior.
- Existing frontend formatting, linting, type checks, tests, and production build.
- Real browser-to-Go flows: login, refresh restoring session, list/detail, back/forward, search, status/department filters, pagination, logout, and expired/revoked-session handling. Use the existing portal's safe reporter credentials on an isolated database. Mocked browser fixtures alone do not prove this requirement.
- A documented cutover from one active Node runtime/worker to one active Go runtime/worker with preserved pending work. Do not perform an unrequested public deployment.

If external credentials, PostgreSQL access, browser tools, or the race toolchain block a check, finish independent work and state the exact blocker and remaining command. Never invent successful real Meta or browser verification. Never print/commit secrets, raw tokens, or private production payloads.

Finish with what changed, actual checks run and their outcomes, preserved frontend/API compatibility evidence, exact PowerShell startup/migration commands, cutover/rollback instructions, and remaining user actions. Do not call the migration complete unless the Go backend builds and required frontend-to-Go integration has actually been demonstrated, or clearly label the result partial with the specific missing evidence.
```
