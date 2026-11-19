# Reporter portal extension

This extension implements the owner's reporter-portal requirements over the original backend-only release. WhatsApp remains the only reporting channel. The portal reads all departments' tickets; administration stays in protected bearer-token APIs and Postman. No personal WhatsApp account is converted or registered as a bot sender.

## Run locally

Use Go 1.26+, Node 24 and PostgreSQL 17+. The Go migration is still awaiting real PostgreSQL/browser acceptance; the original Node backend remains available for rollback. See [current migration status and cutover](go-migration-contract.md). From the repository root:

```powershell
npm ci
npm ci --prefix frontend
if (!(Test-Path .env)) { Copy-Item .env.example .env }
go mod download
docker compose up -d postgres
```

Edit `.env` locally: database URL, actual Meta **test sender** configuration, admin setup credentials, and `PORTAL_ORIGIN=http://localhost:5173`. Do not replace an existing `.env` or rerun admin setup to change a password.

```powershell
go run ./cmd/migrate
# First installation only; refuses to reset an existing admin:
go run ./cmd/adminsetup
go run ./cmd/api
```

In another terminal from the repository root:

```powershell
npm run dev --prefix frontend
```

Open http://localhost:5173. Keep `localhost` consistent: `127.0.0.1:5173` is a different Origin and cookie host. The Vite proxy preserves the browser Origin and forwards `/api` to `127.0.0.1:3000`. No CORS wildcard or frontend token storage is needed. The app has no WhatsApp hyperlink because no verified test-bot destination was supplied; the guidance tells reporters to send `/report` to their configured test bot.

## Deliberate account provisioning

Migration `002_reporter_portal.sql` adds nullable paired credentials to existing reporters without deleting or changing identities, phone bindings, active flags, tickets, or actions. Until provisioned, an existing reporter can continue using authorized WhatsApp intake but cannot log in to the portal. Identify these records by `username: null` in the protected reporter list. There is no implicit password reset or shared default password.

1. Log in as admin using the existing Postman **Login** request.
2. For each existing reporter, select its stable `reporterId`, fill unique `reporterUsername` and `reporterPassword` environment values, and run **Provision existing reporter credentials**. Both fields are required together on first provisioning.
3. Deliver each individual's credentials privately through your normal administrative process. Credentials are not automatically messaged by the bot.
4. New **Create reporter** requests require department, phone, username, and password. The active flag defaults to true.

Username normalization is trim + lowercase, followed by ASCII validation: 3-64 characters, first character a letter or digit, remaining characters letters, digits, `.`, `_`, or `-`. `AKADEMIK` and `akademik` are the same username. PostgreSQL enforces normalized uniqueness. Department labels are independent and may be shared. Passwords are not trimmed: 12-1,024 UTF-16 code units, without NUL. Go preserves Node's salted scrypt format and parameters, including using the hex salt as text bytes. Existing passwords need no reset.

The protected `PATCH /api/reporters/:id` accepts `username` and/or `password` for provisioned accounts. Password and username changes revoke every portal session in the same transaction. Deactivation does likewise and preserves the existing draft-cancellation behavior. Reactivation does not restore deleted sessions. Password-only changes do not affect WhatsApp authorization or cancel a draft. Phone/department/credential updates preserve reporter IDs. Physical deletion cascades portal sessions while preserving submitted tickets/actions and historical department snapshots under the original rules.

Administrative reporter responses include the username but never password hashes. The Postman collection has separate password/username update requests and blank local secret variables; do not export live secrets.

## Portal API contract

All paths below are separate from the existing admin API. Admin bearer tokens do not authenticate these paths; reporter cookies/tokens do not authenticate admin routes.

| Method and path                | Behavior                                                                                                                                                                             |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `POST /api/portal/auth/login`  | `{ username, password }`; sets the cookie and returns `{ id, username, department_name }`. Generic 401 for invalid, inactive, or unprovisioned credentials; five attempts/minute/IP. |
| `GET /api/portal/auth/me`      | Returns the current account's ID, username, and current department label; requires a live session and active reporter.                                                               |
| `POST /api/portal/auth/logout` | Revokes the presented session, clears the cookie, returns 204; idempotent for expired sessions.                                                                                      |
| `GET /api/portal/tickets`      | Authenticated shared history; `q`, `status`, `department`, `page`, `limit`.                                                                                                          |
| `GET /api/portal/tickets/:id`  | Authenticated detail, including tickets whose reporter was deleted.                                                                                                                  |

The list returns `{ data, total, departments, page, limit }`. `departments` contains all distinct historical ticket snapshots, independent of current filters/page. List, count, and options share a read-only repeatable-read snapshot. Search matches reference or problem, case-insensitively; `%`, `_`, and backslash are literal input. Filters combine with AND. Sorting is `created_at DESC, id DESC`. Page defaults to 1; limit defaults to 20 and cannot exceed 100. The UI requests 12 per page.

Each ticket is an explicit SQL allowlist: `id`, `reference`, `department_name`, `problem`, `location`, `status`, `created_at`, `updated_at`, `resolved_at`. No ticket reporter/session ID, action data, internal editor IDs, phone numbers, hashes, or credentials are queried or returned. Dates serialize as unambiguous UTC ISO strings; the UI formats them in Indonesian with `Asia/Jakarta` and a WIB label. Status mapping: `open` → Terbuka; `in_progress` → Diproses; `resolved` → Selesai.

## Browser security and production hosting

The random 32-byte opaque session token exists only in an HttpOnly cookie named `tuntashq_reporter`; only its SHA-256 digest is stored in `reporter_sessions`. Cookie/session lifetime is one hour. Cookie scope is `/api/portal`, SameSite Strict, no Domain attribute; Secure is enabled in production. Every protected request checks expiry and current reporter activation. Login takes the same reporter lock as administrative updates and rechecks the verified hash before inserting a session, preventing a concurrent password change/deactivation from issuing an authorized stale session.

Cookie mutations (login and logout) require both the exact configured Origin and `X-TuntasHQ-Request: 1`. Requests with missing, mismatched, or `null` Origin are rejected. There are no reporter ticket mutations. Existing admin bearer/Postman behavior remains unchanged. Tokens are never returned in JSON or stored in local/session storage. Protected state is unmounted on any authentication failure, and returning to the browser tab revalidates the session. Logout only clears account state after server revocation succeeds; network failures offer retry.

Production uses one public **HTTPS origin**. Set `NODE_ENV=production` and `PORTAL_ORIGIN=https://your-portal.example` (no trailing slash). Build both applications:

```powershell
go build -o bin/tuntashq.exe ./cmd/api
npm run build --prefix frontend
./bin/tuntashq.exe
```

After acceptance, serve `frontend/dist` through your HTTPS reverse proxy/static server, route `/api/*` to the Go backend, and fall back to `index.html` for frontend `/login` and `/tickets/*` routes. Preserve the incoming Origin header; do not enable cross-origin browser credentials. Route `/webhooks/whatsapp` separately to the same backend if needed for Meta. Bind the backend/database privately. Do not serve the source `frontend/` folder or test fixture pages in production. For example, within an existing TLS-enabled nginx server block:

```nginx
root /absolute/deployment/frontend/dist;
location /api/ { proxy_pass http://127.0.0.1:3000; }
location /webhooks/whatsapp { proxy_pass http://127.0.0.1:3000; }
location / { try_files $uri $uri/ /index.html; }
```

TLS provisioning and public deployment are operator setup, not performed by this change. A Vite development/preview server is not the public production server.

## Verification commands and evidence

```powershell
npm run check
npm run check:go
npm run test:integration:go
npm run test:password-parity
npm run test:contracts
npm run check --prefix frontend
# Starts actual Go + PostgreSQL and Vite itself; ports 3000/5173 must be free:
npm run test:browser:go
# While the Vite dev server is running, with an installed Chrome/Edge/Chromium:
npm run test:browser --prefix frontend
```

Set `TEST_DATABASE_URL` to a disposable PostgreSQL database ending in `_test`; each integration test creates/drops its own schema. The 8 portal PostgreSQL tests cover login, session hashing/expiry, unauthenticated access, shared visibility, exact response fields, admin/reporter separation, revocation, reactivation, logout/Origin protection, provisioning/rollback, retained tickets, full-dataset filtering/pagination, and login/deactivation races. The original 26 backend integration tests remain. They use synthetic intake events, not Meta requests.

The frontend's 5 Node tests cover presentation semantics, safe text, Indonesian/Jakarta timestamps, filter options, API cookie behavior, and expiry signaling. `/tests/browser.html` runs 8 browser fixture scenarios for protected-link return, duplicate/invalid login, filters/pagination, out-of-order responses, loading/empty/error/retry, missing detail, expiry, and logout. The fixture page is only a development test entry and is excluded from the production build. Its fetch responses are mocked and do not prove backend integration. `test:browser` writes ignored `frontend/test-results/browser.html`, exits nonzero unless all scenarios report success, and accepts `CHROME_PATH` if the default executable cannot be found.

Before accepting the extension, inspect real rendered login, desktop list/detail (1,440px), tablet (768px), and mobile cards/detail (375px), including keyboard focus, browser back/forward, long original content, and reduced motion. Also sign in against the actual database, then revoke access through the admin API while the browser remains open.

Earlier portal execution could not connect to local PostgreSQL (`connect EACCES 127.0.0.1:55432`); all 34 Node integration cases stopped in fixture setup. The old mocked browser runner had no successful DOM result. During the Go migration, PostgreSQL access was also denied on ports 55439/55441. The new real browser runner therefore stopped during database fixture setup, before browser execution. No real browser-to-Go pass is claimed. It exercises login, refresh, shared list/detail, history navigation, filters, pagination, responsive layouts, logout, database expiry and admin revocation without mocking portal responses. Its isolated Go host has a test-only expiry control that is absent from `cmd/api`; its Meta transport is disabled. See [the current execution record](verification.md#go-migration-execution-record). Real Meta inbound/caption/timestamp/end-to-end verification remains incomplete.
