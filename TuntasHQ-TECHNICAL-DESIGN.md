# TuntasHQ — Release-one technical design

Version: 0.1  
Date: 11 November 2026  
Status: Selected defaults accepted by the product owner on 11 November 2026; not implemented or runtime-verified

This document supports [PRD v0.24](TuntasHQ-PRD.md). The owner delegated selection of practical solutions for the remaining technical gaps. These choices can be revised when actual integration evidence requires it; they are not additional owner-authored requirements.

## 1. Architecture and development setup

Use one Node.js/TypeScript application, Express for HTTP routing, and PostgreSQL accessed through `pg`. Use SQL migrations and explicit service functions for conversations, reporters, tickets/actions, and outgoing messages. Keep runtime input validation at API/webhook boundaries; TypeScript types alone do not validate external JSON.

Run the HTTP server and one lightweight database-backed outgoing/expiration worker in the same application initially. One database is the source of truth. No Redis, broker, microservices, or separate scheduler service is needed for this demo.

Local development uses PostgreSQL, Postman, and a public HTTPS tunnel to the webhook. Choose a tunnel only when implementing the real integration gate; do not publish admin credentials or a development database. Expose the necessary webhook path and require admin authentication on administrative routes.

The owner's existing personal WhatsApp is the reporter. Meta's test number is the bot. Do not register the personal number as the API sender. The test setup must be verified live before declaring the integration complete. Meta advertises test resources on its [developer hub](https://whatsappbusiness.com/developers/developer-hub/).

## 2. Admin authentication

Choose opaque bearer tokens backed by database sessions. JWT claims and refresh-token rotation are unnecessary for a single-admin Postman demo.

1. A setup command creates exactly one admin from locally supplied username/password configuration. It must not silently reset an existing admin.
2. Store a salted password hash. Selected implementation: asynchronous Node `crypto.scrypt`, random salt, explicit tested work/memory parameters, and constant-time comparison. Store parameters with the hash; never retain plaintext credentials. Node documents the primitive in its [crypto reference](https://nodejs.org/api/crypto.html#cryptoscryptpassword-salt-keylen-options-callback).
3. Valid login returns a cryptographically random 32-byte token. Store only its cryptographic hash in `admin_sessions`, with admin ID and a one-hour expiration.
4. Postman sends `Authorization: Bearer <token>`. Middleware checks the token hash, expiration, and existing admin. Missing, invalid, and expired tokens receive 401.
5. Reject invalid login credentials with a generic error and apply a small login-attempt limit. The demonstration has no public signup, refresh-token flow, or password-recovery screen. Rerunning login obtains a new token.

Redact tokens, passwords, and integration secrets from logs and exported Postman collections. Local credentials and actual tokens do not belong in committed collection examples.

## 3. Suggested API surface

All `/api` routes below except login require the admin token. The webhook instead uses provider verification and signature validation.

| Method/path | Purpose |
| --- | --- |
| `POST /api/auth/login` | Username/password to bearer token and expiration |
| `POST /api/reporters` | Create department label, normalized number, active flag |
| `GET /api/reporters` | Paginated reporter list |
| `GET /api/reporters/:id` | Reporter detail |
| `PATCH /api/reporters/:id` | Update label, number, or active flag |
| `DELETE /api/reporters/:id` | Delete user while retaining submitted tickets/actions |
| `GET /api/tickets` | Paginated submitted tickets; optional status filter |
| `GET /api/tickets/:id` | Original report, department snapshot, status, chronological actions |
| `POST /api/tickets/:id/actions` | Add ordinary action, with automatic first progress transition |
| `PATCH /api/tickets/:id/actions/:actionId` | Edit details only; no reassignment/type/status changes |
| `DELETE /api/tickets/:id/actions/:actionId` | Delete ordinary action only |
| `POST /api/tickets/:id/resolve` | Create final action and resolve Open/In progress ticket |
| `GET /webhooks/whatsapp` | Provider subscription verification challenge |
| `POST /webhooks/whatsapp` | Authenticated provider-event ingestion |

There is no generic ticket-status update, reopen, delete-ticket, or edit-original-report endpoint. Use 400 for malformed/invalid input, 401 for admin authentication failures, 404 for missing resources, 409 for duplicates or invalid lifecycle operations, and 5xx for recoverable internal failures. Return structured errors with a stable code and short explanation.

## 4. Minimal database relationships

| Table | Key choices |
| --- | --- |
| `admins` | ID, unique username, password hash/parameters, timestamps |
| `admin_sessions` | Hashed unique token, admin ID, expiration |
| `reporters` | ID, department label, unique normalized number, active flag, phone-binding timestamp, timestamps |
| `reporting_sessions` | ID, reporter ID, bound phone, state, answers, latest provider time, deadline, revision, terminal reason |
| `tickets` | ID, unique public reference, unique originating session reference, nullable reporter ID, department snapshot, original answers, status/timestamps |
| `ticket_actions` | ID, ticket ID, ordinary/final kind, details, creator/time, last editor/time |
| `incoming_events` | Unique provider message ID, provider/receipt times, authorized binding/session, processing outcome |
| `outgoing_messages` | Purpose, target binding, session/ticket ID, applicable state/revision, logical dedupe key, attempts/outcome |

Choose UUIDs for stable internal IDs. Keep public references separate; their exact display format does not affect identity.

Use a partial uniqueness constraint for one active reporting session per reporter, a unique originating-session reference for ticket submission, and a unique final action per ticket. Add nonblank text/length and valid-status/type constraints where appropriate. Do not infer current status by counting actions: ordinary actions are deletable.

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

Old timer callbacks carry a session ID/revision and cannot expire refreshed or replacement sessions. The deadline is durable and not restarted after process restart. JavaScript timer cancellation is only an optimization; Node does not guarantee exact callback timing or order. See [Node timer scheduling](https://nodejs.org/api/timers.html#settimeoutcallback-delay-args).

A one-second polling interval is a selected demo implementation target, not a guarantee that the user's phone receives a notice at exactly 600 seconds. At startup, expired sessions are marked terminal before accepting their late answers; applicable notices can be recovered.

## 7. Outgoing messages and failure boundaries

Use a database outbox: save the state change and intent to send in one transaction. Purposes include problem prompt, location prompt, unsupported-input guidance, cancellation acknowledgment, expiration/error notice, and submitted-ticket acknowledgment. A timeout notice has a session association even though it has no ticket; do not model every outgoing record as requiring a ticket ID.

Each logical message has a unique deduplication key. Before dispatch, recheck target authorization/phone binding and whether its purpose remains relevant. A question is relevant only to the same active session/question; an expiration notice only to its terminal expired session with no replacement session. Stale work is cancelled rather than sent.

Use bounded retries for known transient failures. Retry a question only while its question remains current. Never fail a committed ticket because its acknowledgment failed. For an unrecoverable unsubmitted draft error, terminalize it and queue the general cancellation notice if storage/provider access makes that possible. Never reuse that notice for a submitted ticket.

Once a provider call is in flight, cancellation cannot guarantee recall. A network timeout after provider acceptance can make delivery outcome ambiguous. Avoid concurrent duplicate sends and show ambiguous failures in operational logs; do not promise exactly-once WhatsApp delivery or blindly create new logical messages. Provider messaging-window rules still apply to delayed recovery sends and must be validated at integration time.

## 8. Ticket/action transactions

Use a single database client for every statement in one `pg` transaction; release it in a finally block. This is required by the driver's transaction model. See [node-postgres transactions](https://node-postgres.com/features/transactions).

| Operation | Atomic behavior |
| --- | --- |
| Submit location | Lock reporter/session; verify live draft; create unique ticket and acknowledgment intent; mark draft submitted |
| Add ordinary action | Lock ticket; reject Resolved; validate details; insert action; change Open to In progress if needed |
| Resolve | Lock ticket; reject already Resolved; validate new final details; insert unique final action; update status/time |
| Edit action | Lock ticket then action; validate ownership/details; update details/editor/time only; final type/link immutable |
| Delete ordinary action | Lock ticket then action; reject final; delete selected entry; leave status unchanged |
| Delete/change number/deactivate reporter | Lock reporter then active session; revoke/cancel state and pending draft messages; preserve submitted tickets/actions |

Keep the lock order consistent. Concurrent resolution calls serialize: the first may succeed; the next observes Resolved and returns 409. A uniqueness constraint on the final action provides an additional backstop. A repeated HTTP resolution request returns conflict without creating another action.

Use database constraints and status checks together; neither an application-only check nor a TypeScript type is a concurrency guarantee. No direct generic status-update route may bypass these rules.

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

Use controllable clocks and concurrent integration requests for repeatable race checks. Keep one real 10-minute timeout demonstration; shortened test clocks alone do not prove the configured real flow. Synthetic multiple-sender events demonstrate backend isolation, not real access from multiple phones.

## 10. Implementation boundary

This design creates no account, converts no number, installs no package, starts no server, and claims no successful integration. The first implementation action is to prove the real Meta test-number exchange while preserving the personal account, then capture the event contract used by the adapter. If timestamp or test-number assumptions fail, record the evidence and revise the design before claiming acceptance.
