# Clean rebuild verification

## Execution record, 21 November 2026

| Check | Observed result |
| --- | --- |
| Recovery backup | Verified 170 source, test, documentation, configuration example, and operational files by archive CRC and SHA-256 before replacing implementation paths |
| Go formatting, vet, unit and HTTP tests, build | Passed locally. Go 1.27.3 on Windows amd64 |
| PostgreSQL SQL | PostgreSQL 18.7 single-user mode executed migrations 001–004 on the isolated database. SQL checks passed for retained tickets/actions after reporter deletion, final entry protection and deferred constraints, unique ticket per draft, literal search, and callback ordering. The SQL fixture was rolled back |
| Go/PostgreSQL integration and concurrency | Blocked in fixture setup. PostgreSQL listened on 127.0.0.1:55446, while Windows returned WSAEACCES 10013 to PostgreSQL clients. The server also failed its startup ping. A Unix-domain socket attempt received Permission denied |
| Go race detector | Windows Go build requires CGO and a C compiler. With CGO_ENABLED=1 the installed toolchain reported missing gcc. Linux CI runs -race with PostgreSQL |
| Frontend | ESLint, TypeScript, all three Node tests, and the Vite production build passed on Node 24.16.0. The bundler warned about React Router's dependency-level use client directive |
| Browser | Vite reported a listening address. Browser preflight to http://localhost:5173 failed with EACCES and the in-app browser timed out. Authenticated browser flows have no passing run in this session |
| Meta | Synthetic signed payload, challenge, signature rejection, timestamp/skew, caption, receipt and send-response tests passed. Real callback and phone delivery remain pending. The local workspace had no configured Meta test-sender credentials or public callback |
| Database export and restore | TCP was blocked, so pg_dump and pg_restore could not be exercised against the demo database |
| Hosted CI | Workflow updated with required database integration, race, frontend and real-browser checks. No hosted run was triggered in this session |

The recovery archive is under `.recovery/tuntashq-before-rebuild-20261121T142001Z.zip`. The rebuild used an isolated cluster and separate database names. The earlier Compose volume and database are outside the rebuild configuration.

## Verify Go and PostgreSQL

Start the rebuild database from the repository root, then run from `backend`:

```powershell
$env:TEST_DATABASE_URL = 'postgres://tuntashq:rebuild_local_only@127.0.0.1:55446/tuntashq_rebuild_test'
$env:REQUIRE_POSTGRES_TESTS = '1'
gofmt -l cmd internal migrations
go vet ./...
go test -count=1 -v ./...
go build ./...
go test -race -count=1 ./...
```

Each PostgreSQL test uses a newly created schema in the specified `_test` database and drops only that schema on exit. The suite covers duplicate submissions, cancellation, outbox rollback and dispatch recovery, timeout arbitration, stale work, action resolution races and rollback, final-action protection, reporter revocation and expiry, and retention after deletion. A connection error fails the test when the URL is supplied.

## Verify the frontend and real browser

First run `npm run check --prefix frontend` from the repository root. Start the server against an empty `tuntashq_rebuild_browser_test` database in a separate PowerShell window. Keep Meta configuration blank for this isolated run:

```powershell
Set-Location 'C:\Users\arjun\Pictures\project\BeresOps\backend'
$env:DATABASE_URL = 'postgres://tuntashq:rebuild_local_only@127.0.0.1:55446/tuntashq_rebuild_browser_test'
$env:ADMIN_USERNAME = 'admin'
$env:ADMIN_PASSWORD = 'local-browser-fixture-only'
$env:PORTAL_ORIGIN = 'http://localhost:5173'
go run ./cmd/migrate
go run ./cmd/adminsetup
go run ./cmd/server
```

For this test, leave all five Meta settings blank in `backend/.env` or run without a local environment file. Start Vite with `npm run dev --prefix frontend` from the project root, then use a third terminal:

```powershell
Set-Location 'C:\Users\arjun\Pictures\project\BeresOps'
$env:TUNTASHQ_BROWSER_DATABASE_URL = 'postgres://tuntashq:rebuild_local_only@127.0.0.1:55446/tuntashq_rebuild_browser_test'
$env:TUNTASHQ_BROWSER_ADMIN_PASSWORD = 'local-browser-fixture-only'
$env:CHROME_PATH = 'C:\Program Files\Google\Chrome\Application\chrome.exe'
$env:PSQL_PATH = 'C:\Program Files\PostgreSQL\18\bin\psql.exe'
npm run test:browser --prefix frontend
```

Adjust the executable paths for your installation. The runner provisions a reporter through the Go admin API and seeds synthetic shared history into the dedicated database. Chromium exercises the real React app through Vite, Go, and PostgreSQL. It checks login, refresh, list/detail, combined filters, literal search, pagination, mobile overflow, server-side logout, database expiry, and administrative deactivation. Use another empty browser database for a rerun, since the fixture rejects populated databases.

## Live Meta and recovery evidence still needed

1. Configure the provided Meta test sender and an HTTPS callback for `/webhooks/whatsapp`. Keep the personal account registered only as itself and use it as an allowed Meta test recipient.
2. Capture the verification challenge, a real signed inbound message ID/type/timestamp, and a delivered reply. Try an image caption and unsupported input.
3. Keep the phone allowed in Meta while absent or inactive in TuntasHQ, and confirm it stays silent. Register the same number in TuntasHQ and complete a report. Check exactly one ticket and the received acknowledgment.
4. Let a real session expire after ten minutes. Observe the notice, confirm a late answer cannot submit, and start a new report. Confirm the known behavior of splitting an answer across messages.
5. Use Postman to confirm resolution, retained history, separation of the two authentication methods, and account access revocation.
6. Make a private PostgreSQL export and restore it into a separately named empty database. Verify record counts and sample relationships before recording a recovery pass.
