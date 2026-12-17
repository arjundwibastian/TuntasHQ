# TuntasHQ — Release-one technical design

- Version 0.3, clean rebuild
- Date 21 November 2026
- Status technical design for the clean rebuild

This document supports [PRD v0.26](TuntasHQ-PRD.md). Both applications are rebuilt. The [Go starter](go-service-starter.md) governs package boundaries and HTTP conventions. See [API contracts](docs/api-contract.md) and [reporter portal](docs/reporter-portal.md). Earlier design material is retained in [the archive](docs/archive/TuntasHQ-TECHNICAL-DESIGN-v0.1.md).

## 1. Architecture and development setup

The repository contains one Go application in backend/ and a React/TypeScript/Vite portal in frontend/. Run the development and test databases under a separately named PostgreSQL project and volume. The recovery archive and previous database remain available independently.

Use Go net/http, PostgreSQL through pgx/v5, explicit SQL migrations, and constructor injection. cmd/server assembles configuration, database connections, use cases, handlers, transport, and workers. Keep domain entities independent of persistence and HTTP. Use cases define their ports and business rules. Repositories own SQL and transaction isolation. HTTP handlers map input and output DTOs. External provider payloads stay in the HTTP client adapter.

Run the HTTP server and one lightweight database-backed outgoing/expiration worker in the same application initially. One database is the source of truth. No Redis, broker, microservices, or separate scheduler service is needed for this demo.

Give goroutines explicit ownership and cancellation. Shut down HTTP intake/workers cleanly before closing the database pool. Database state, not a goroutine or timer handle, remains authoritative. Preserve `HOST`, `PORT` (default 3000), `PORTAL_ORIGIN`, Meta configuration, and other existing environment-variable behavior; keep `NODE_ENV` as a compatibility alias for cookie/production behavior unless an additive replacement is documented and tested.

Local development uses PostgreSQL, Postman, and a public HTTPS tunnel to the webhook. Choose a tunnel only when implementing the real integration gate; do not publish admin credentials or a development database. Expose the necessary webhook path and require admin authentication on administrative routes.

The owner's existing personal WhatsApp is the reporter. Meta's test number is the bot. Do not register the personal number as the API sender. The test setup must be verified live before declaring the integration complete. Meta advertises test resources on its [developer hub](https://whatsappbusiness.com/developers/developer-hub/).

## 2. Admin authentication

Use opaque bearer tokens backed by database sessions for Postman and the admin portal. The portal keeps the token in memory for the current page.

1. A setup command creates exactly one admin from locally supplied username/password configuration. It must not silently reset an existing admin.
2. Preserve the existing salted scrypt encoding for both admins and reporters: `scrypt$32768$8$1$<32-lowercase-hex-character-salt>$<128-lowercase-hex-character-derived-key>`. The current Node code passes the salt's hex string as text to scrypt; Go verification must use those same UTF-8 salt-string bytes, not decode the salt into 16 raw bytes. Derive 64 bytes with N=32768, r=8, p=1 and compare in constant time. Use `crypto/rand`, `golang.org/x/crypto/scrypt`, and `crypto/subtle`; validate stored parameters before deriving. Verify the stored format with a known-answer fixture and password validation tests. Do not switch to bcrypt, reset credentials, or reseed users to hide an incompatibility. See [Go scrypt](https://pkg.go.dev/golang.org/x/crypto/scrypt).
3. Valid login returns a cryptographically random 32-byte token. Store only its cryptographic hash in `admin_sessions`, with admin ID and a one-hour expiration.
4. Postman sends `Authorization: Bearer <token>`. Middleware checks the token hash, expiration, and existing admin. Missing, invalid, and expired tokens receive 401.
5. Reject invalid login credentials with a generic error and apply a small login-attempt limit. The demonstration has no public signup, refresh-token flow, or password-recovery screen. Rerunning login obtains a new token.

Redact tokens, passwords, and integration secrets from logs and exported Postman collections. Local credentials and actual tokens do not belong in committed collection examples.

## 3. Suggested API surface

All administrative `/api` routes below except login require the admin token. Reporter portal routes under `/api/portal` instead use their existing reporter cookie/session middleware; do not apply the admin bearer guard to them. The webhook uses provider verification and signature validation.

| Method/path | Purpose |
| --- | --- |
| `POST /api/auth/login` | Username/password to bearer token and expiration |
| `POST /api/auth/logout` | Revoke the authenticated bearer token |
| `POST /api/reporters` | Create department label, credentials, and optional normalized phone |
| `GET /api/reporters` | Paginated reporter list |
| `GET /api/reporters/:id` | Reporter detail |
| `PATCH /api/reporters/:id` | Update label, number, or active flag |
| `DELETE /api/reporters/:id` | Delete user while retaining submitted tickets/actions |
| `GET /api/tickets` | Paginated submitted tickets; optional status filter |
| `GET /api/tickets/:id` | Report fields, department snapshot, status, chronological actions |
| `PATCH /api/tickets/:id` | Edit the problem or location |
| `DELETE /api/tickets/:id` | Hide the ticket and record the deletion |
| `POST /api/tickets/:id/actions` | Add ordinary action, with automatic first progress transition |
| `PATCH /api/tickets/:id/actions/:actionId` | Edit details only; no reassignment/type/status changes |
| `DELETE /api/tickets/:id/actions/:actionId` | Delete ordinary action only |
| `POST /api/tickets/:id/resolve` | Create final action and resolve Open/In progress ticket |
| `GET /webhooks/whatsapp` | Provider subscription verification challenge |
| `POST /webhooks/whatsapp` | Authenticated provider-event ingestion |
| `POST /api/portal/auth/login` | Reporter credentials; return account JSON and set the existing HttpOnly session cookie |
| `GET /api/portal/auth/me` | Existing authenticated account JSON |
| `POST /api/portal/auth/logout` | Revoke reporter session, clear cookie, return 204 |
| `GET /api/portal/tickets` | Shared read-only history with existing search/filter/pagination contract |
| `POST /api/portal/tickets` | Create a web ticket from the authenticated reporter's form |
| `GET /api/portal/tickets/:id` | Safe existing ticket-detail allowlist |

Progress and resolution have dedicated action endpoints. Use 400 for malformed or invalid input, 401 for authentication failures, 404 for missing resources, 409 for duplicates or invalid lifecycle operations, and 5xx for recoverable internal failures. Return structured errors with a stable code and short explanation.

## 4. Minimal database relationships

| Table | Key choices |
| --- | --- |
| `admins` | ID, unique username, password hash/parameters, timestamps |
| `admin_sessions` | Hashed unique token, admin ID, expiration |
| `reporters` | Existing ID, label/number/active/binding fields plus portal username/password hash introduced by migration 002 |
| `reporter_sessions` | Existing reporter cookie-token SHA-256 digest, reporter association, expiration |
| `reporting_sessions` | ID, reporter ID, bound phone, state, answers, latest provider time, deadline, revision, terminal reason |
| `tickets` | ID, unique public reference, source, WhatsApp session or optional web idempotency key, nullable reporter ID, department snapshot, report fields, status/timestamps, deletion metadata |
| `ticket_actions` | ID, ticket ID, ordinary/final kind, details, creator/time, last editor/time |
| `incoming_events` | Unique provider message ID, provider/receipt times, authorized binding/session, processing outcome |
| `outgoing_messages` | Purpose, target binding, session/ticket ID, applicable state/revision, logical dedupe key, attempts/outcome |

Choose UUIDs for stable internal IDs. Keep public references separate; their exact display format does not affect identity.

Use a partial uniqueness constraint for one active WhatsApp session per reporter, a unique originating session for WhatsApp tickets, a unique web idempotency key per reporter, and a unique final action per ticket. Web submissions lock the reporter while reading the current department and checking for retries. Admin deletion marks a ticket as deleted, hides it from queries, and cancels queued ticket acknowledgments.

Physical reporter deletion is supported. Select `tickets.reporter_id ON DELETE SET NULL`; never cascade-delete tickets or actions from a reporter. Ticket detail uses the saved department label, so it works without a surviving reporter row. UUIDs are not reused. This is the selected way to preserve tickets after actual user deletion; soft delete is not required.

Deleting a reporter must cancel live sessions and suppress applicable pending outgoing work in the same operation. Preserve a terminal session/event identity for deduplication, with nullable reporter associations as needed. Do not cascade-delete the originating-session identity of a saved ticket. An old event/session cannot be reattached to a different user merely because the phone number is registered again.

A separate department table and separate status-history table are deferred. Department-label changes apply to that reporter record; old ticket snapshots stay unchanged. No promise is made that changing one reporter renames other reporters in the same department.

## 5. Incoming message processing and clocks

Verify the webhook signature against the raw request body before trusting the sender. Separate messages from delivery/read-status callbacks. A status callback is never user activity.

The integration spike must capture a real incoming message and confirm how the provider message ID, type, sender, user-message timestamp, and caption are represented. Treat a provider timestamp as the integration's representation of user-message time, not proof of the exact instant a disconnected phone's Send button was pressed. Meta's public webhook reference was rate-limited during this document review, so precise field semantics still require live verification.

Persist provider time and backend receipt time separately in UTC. Use provider time plus 10 minutes for the inactivity anchor. Ignore duplicate IDs before any state/timeout change. Older events cannot move the saved last-user-message time backward or answer a newer session. Same-timestamp distinct events are serialized in backend admission order; this does not claim perfect reconstruction of phone-side ordering.

Reject malformed/missing timestamps as integration errors, and do not let implausible future timestamps create arbitrarily long sessions. Record an explicit configured clock-skew check in the adapter during implementation. Do not silently switch between sent-time and receipt-time deadlines. Fix a failed timestamp mapping before passing the real-integration milestone.

## 6. Selected timeout/message arbitration

### Admission boundary

Serialize short database operations for one reporter through a lock on the reporter/session binding. Both message handling and expiration work must use the same lock order. Read the database wall clock after obtaining the relevant lock, not merely at transaction start.

Inside this serialized operation:

1. Recheck current number ownership, active status, event duplication, and draft identity.
2. If a draft is already terminal, do not resume it. A new fresh standalone `/report` may create a replacement draft.
3. If the active draft's current deadline has been reached, expire it before using an answer. At exact equality, expiry wins. Do this even if the worker has not run.
4. Otherwise process the fresh user message, advance/preserve its question as appropriate, and set `last_user_message_at` to the later of current provider time and the saved latest time. Set deadline to that value plus 10 minutes while still active.
5. Commit the incoming processing outcome, session changes, and applicable outgoing work together. Never await an external WhatsApp request while holding the transaction lock.

A valid activity transaction admitted before the deadline can finish while the timer waits; after its commit the timer sees the updated state/revision and does nothing. If expiration is committed first, the late message cannot revive the session. If the message reaches the lock only after the deadline, it loses regardless of earlier HTTP/socket arrival or phone timestamp. This explicit boundary avoids ambiguous “simultaneous” results.

PostgreSQL row locks serialize competing updates until the owning transaction completes. The implementation must consistently use this boundary, including worker paths. See [PostgreSQL row-level locking](https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-ROWS).

### Worker and stale work

Store `expires_at` and a session revision in PostgreSQL. A small worker checks due sessions about once per second while running, revalidates them under the same lock, and atomically records terminal expiration plus one logical outgoing cancellation job. A separate task claim prevents two workers from dispatching the same pending logical job concurrently.

Old timer callbacks carry a session ID/revision and cannot expire refreshed or replacement sessions. The deadline is durable and not restarted after process restart. Stopping a Go timer/ticker or cancelling a context is only an optimization; every timeout mutation must still recheck the database state and deadline under the same lock.

A one-second polling interval is a selected demo implementation target, not a guarantee that the user's phone receives a notice at exactly 600 seconds. At startup, expired sessions are marked terminal before accepting their late answers; applicable notices can be recovered.

## 7. Outgoing messages and failure boundaries

Use a database outbox: save the state change and intent to send in one transaction. Purposes include problem prompt, location prompt, unsupported-input guidance, cancellation acknowledgment, expiration/error notice, and submitted-ticket acknowledgment. A timeout notice has a session association even though it has no ticket; do not model every outgoing record as requiring a ticket ID.

Each logical message has a unique deduplication key. Before dispatch, recheck target authorization/phone binding and whether its purpose remains relevant. A question is relevant only to the same active session/question; an expiration notice only to its terminal expired session with no replacement session. Stale work is cancelled rather than sent.

Use bounded retries for known transient failures. Retry a question only while its question remains current. Never fail a committed ticket because its acknowledgment failed. For an unrecoverable unsubmitted draft error, terminalize it and queue the general cancellation notice if storage/provider access makes that possible. Never reuse that notice for a submitted ticket.

Once a provider call is in flight, cancellation cannot guarantee recall. A network timeout after provider acceptance can make delivery outcome ambiguous. Avoid concurrent duplicate sends and show ambiguous failures in operational logs; do not promise exactly-once WhatsApp delivery or blindly create new logical messages. Provider messaging-window rules still apply to delayed recovery sends and must be validated at integration time.

## 8. Ticket/action transactions

Use one `pgx.Tx` for every statement in a transaction. Repositories participating in that operation must execute through that transaction, never through the pool in the middle of the operation. Defer rollback for failure paths, explicitly commit on success, and propagate context and errors. Use a small common query interface implemented by the pool and transaction where it avoids duplicate SQL. A separate pool query is not part of the transaction. See [pgxpool transaction methods](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool).

| Operation | Atomic behavior |
| --- | --- |
| Submit location | Lock reporter/session; verify live draft; create unique ticket and acknowledgment intent; mark draft submitted |
| Add ordinary action | Lock ticket; reject Resolved; validate details; insert action; change Open to In progress if needed |
| Resolve | Lock ticket; reject already Resolved; validate new final details; insert unique final action; update status/time |
| Edit action | Lock ticket then action; validate ownership/details; update details/editor/time only; final type/link immutable |
| Delete ordinary action | Lock ticket then action; reject final; delete selected entry; leave status unchanged |
| Delete/change number/deactivate reporter | Lock reporter then active session; revoke/cancel state and pending draft messages; preserve submitted tickets/actions |

Keep the lock order consistent. Concurrent resolution calls serialize: the first may succeed; the next observes Resolved and returns 409. A uniqueness constraint on the final action provides an additional backstop. A repeated HTTP resolution request returns conflict without creating another action.

Use database constraints and status checks together; neither an application-only check nor a Go type is a concurrency guarantee. No direct generic status-update route may bypass these rules.

## 9. Verification and evidence checklist

Build a committed Postman collection with a token environment variable and safe examples. Do not include real credentials or private tokens.

| Verification | Evidence |
| --- | --- |
| One-SIM real integration | Personal account unchanged; captured inbound event and delivered reply |
| App allowlist versus Meta test allowlist | Same real phone ignored when absent/inactive in app DB, processed when registered |
| State machine | Commands, caption extraction, unsupported input, fresh drafts, and immutable submitted answers |
| Time/races | Before deadline, exact boundary, after deadline, refreshed session, simultaneous answer/expiry, and restart |
| Draft failures | Question-send failure, storage failure, outbox failure, stale notices, and no false ticket claims |
| Action integrity | Blank rejection, first progress transition, both resolution paths, repeated/concurrent resolution, final-entry protection |
| History | Reporter rename/number change/deletion, retained snapshots, distinct reporters sharing department label |
| Recovery | Export/restore of demo database; distinguish verified restoration from merely having a backup command |
| Frontend integration | Chromium uses real Vite, Go, and PostgreSQL for authenticated portal flows |
| Data/auth integrity | Repeat migration checks, use deliberate account setup, and verify hashed storage, cookies, and session revocation |

Use controllable clocks and concurrent integration requests for repeatable race checks. Keep one real 10-minute timeout demonstration; shortened test clocks alone do not prove the configured real flow. Synthetic multiple-sender events demonstrate backend isolation, not real access from multiple phones.

## 10. Rebuild contracts and data

Development uses new databases for the application, integration tests, and browser tests. The rebuild does not connect to existing database volumes by default. Preserve migration 001–003 byte-for-byte and keep the checksum ledger. Migration 004 adds outbox lookup indexes.

REST responses use the starter envelopes documented in the API contract. The portal list places total and department options in meta alongside page, limit, and has_more. Meta verification and successful event ingestion return plaintext as the provider expects.

Serve the production portal and API behind the same HTTPS origin. The proxy forwards /api/ and /webhooks/whatsapp to Go, serves the built frontend, and falls back to index.html for portal routes. Forward the original Origin. If trusted proxy IP handling is enabled, set X-Real-IP from the proxy's known peer address.

Read [verification](docs/verification.md) for test commands, the execution record, and live Meta evidence still needed.
