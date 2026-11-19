# TuntasHQ — Product Requirements Document

Version: 0.25 — Go backend migration amendment\
Date: 19 November 2026\
Status: Approved v0.24 baseline, amended by the owner's Go migration and frontend-preservation request on 19 November 2026\
Product owner: Arjun Dwi Bastian  
Release: Personal demo, WhatsApp intake, protected Postman API, and existing reporter-portal compatibility

## 1. Document status

The product owner approved the v0.24 baseline on 11 November 2026 and requested a Go backend rewrite with the existing frontend kept connected on 19 November 2026. This amendment replaces the backend language/runtime choice and incorporates preservation of the reporter portal already present in the checkout. Source inspection confirms a Node.js/TypeScript backend and a React/Vite frontend exist; it does not establish successful runtime or live Meta verification.

- **Owner decision:** behavior explicitly chosen in the discussion.
- **Selected default:** a practical choice made under the owner's instruction to resolve the remaining gaps. It can be edited without reopening settled decisions.
- **Future:** excluded from release one.

Earlier decisions are preserved in [the v0.23 archive](docs/archive/TuntasHQ-PRD-v0.23.md) and [the approved v0.24 baseline](docs/archive/TuntasHQ-PRD-v0.24.md). Authentication mechanics, database relationships, locking, recovery, and migration constraints are specified in [the technical design](TuntasHQ-TECHNICAL-DESIGN.md). Preserve the implemented [reporter-portal extension](docs/reporter-portal.md); its current routes, schemas, and tests define compatibility details that the older backend-only scope did not cover.

## 2. Problem and product goal

University staff sometimes send IT problems directly to technicians through WhatsApp because it feels quicker than the provided reporting website. Technicians must copy those reports into a system and can forget to do so.

TuntasHQ records supported WhatsApp reports without manual re-entry. The reporting conversation collects exactly two answers: the problem and its location. The admin operates the resulting tickets through authenticated API requests in Postman.

Release one is a personal demo. The existing read-only reporter portal remains supported during the Go migration. Institutional rollout, staff adoption, production support commitments, and formal document generation are future work.

## 3. Users and fixed constraints

| Actor | Purpose | Release-one access |
| --- | --- | --- |
| Registered reporter | Submit an IT problem | Personal WhatsApp account |
| Provisioned active reporter | Read shared ticket history across all departments | Existing React/Vite portal and cookie-authenticated API |
| Single admin (the project owner) | Manage reporter records, tickets, and actions | Login and protected Postman API |
| Unknown or inactive sender | No authorized reporting access | No bot reply, reporting draft, or ticket |

**Owner decisions**

- Backend: Go (Golang), replacing the existing Node.js/TypeScript backend. Keep React/TypeScript/Vite for the frontend.
- Preserve the existing frontend's functionality and API contracts through the rewrite; this is not a frontend redesign.
- One pre-created admin account; no public admin signup.
- Reporter user records have stable user IDs and editable phone numbers.
- Reporter names are department names, not personal names.
- Multiple reporter records/numbers can share one department name.
- Tickets link to user IDs and save the department name as a historical snapshot.
- Changing a phone number preserves the user ID and submitted ticket links.
- Deleting a reporter preserves submitted tickets and their action entries.
- The owner has one SIM and will not convert their personal WhatsApp account.

**Selected defaults**

- One application, one PostgreSQL database, one demo institution.
- Indonesian bot copy.
- A department name is a label on a reporter record. A separate department-management API is unnecessary for this release.
- One normalized phone number per reporter record, unique among existing reporter records.
- Keep an active/inactive flag so access can be revoked without deleting a record.

## 4. Scope and completion criteria

### Included

| Area | Included behavior |
| --- | --- |
| Intake | Official WhatsApp integration; registered-sender check; `/report`; problem and location questions |
| Conversation | Persistent draft; one active draft per reporter; `/cancel`; repeated-command handling; 10-minute inactivity deadline; automatic cancellation notice |
| Content | Text and image-caption text; no media download or analysis |
| Admin | Login/token, reporter CRUD, ticket list/detail, action create/read/update/delete within the rules below, ticket resolution |
| Existing reporter portal | Preserve login/logout/session checks, shared ticket list/detail, search, filters, pagination, and read-only field restrictions through the Go API |
| Reliability | Duplicate incoming-message protection, durable state, atomic ticket/status changes, recoverable outgoing work |
| Demo evidence | Real WhatsApp conversation, persisted ticket, authenticated Postman walkthrough, negative and recovery checks |

### Excluded

- New frontend features/redesign, public registration, multiple admins, multi-institution support, and group chats. Preserving the existing reporter portal is included.
- Media storage, OCR, transcription, AI troubleshooting, and attachments.
- `/back`, editing submitted problem/location fields, reopening tickets, ticket deletion, and automated assignment/escalation.
- Reporter status lookup, completion/progress notifications, and other proactive messaging beyond the specified draft-cancellation notice.
- Generated reports, recommendation letters, institutional rollout, and production SLA commitments.

### Release-one definition of done

The owner can demonstrate all of the following:

1. Keep their personal WhatsApp account unchanged and exchange messages with the integration test number.
2. Log in through Postman and manage database-backed reporter records.
3. Complete the two-question conversation and retrieve exactly one saved ticket with the correct department, problem, and location.
4. Add multiple work entries and resolve a ticket with a required new final action; demonstrate both allowed forward status paths.
5. Demonstrate denied API access without a valid token, ignored unregistered messages, timeout/cancellation behavior, duplicate protection, and retained tickets after reporter deletion.

A second SIM, a new website, institutional users, or production onboarding is not required for this demo. The existing frontend must continue to work against the Go backend. Mock-only results do not prove either the real WhatsApp integration or the frontend-to-Go connection.

For the Go migration, also demonstrate: existing admin/reporter passwords still work; database migrations recognize previously applied files; records and sessions remain usable subject to normal expiry/revocation; and the actual React portal can log in, load/refresh ticket list/detail, search/filter/page, log out, and handle expired/revoked sessions against Go without mocked API responses.

## 5. Reporting journey

```text
Reporter: /report
Bot: Apa kendala IT yang Anda alami? Mohon jelaskan dalam satu pesan teks.

Reporter: Printer tidak bisa mencetak.
Bot: Di mana lokasi kendalanya? Mohon sebutkan gedung dan ruangan dalam satu pesan teks.

Reporter: Gedung A, ruang akademik lantai 2.
Bot: Laporan THQ-0012 berhasil dicatat.
     Kendala: Printer tidak bisa mencetak.
     Lokasi: Gedung A, ruang akademik lantai 2.
```

**Selected defaults:** use the exact commands `/report` and `/cancel`; automatically submit after a valid location answer, with no third question. Give each ticket a unique readable reference. Exact reference formatting is an implementation detail.

The final acknowledgment means the ticket has been saved. It promises no technician response time or resolution. An unfinished, cancelled, or expired draft is not a ticket.

## 6. Conversation and input rules

### 6.1 States and commands

| Current state/input | Result |
| --- | --- |
| Idle + standalone `/report` | Start a fresh draft; ask for the problem |
| Waiting for problem + valid answer | Save problem; ask for location |
| Waiting for location + valid answer | Save one Open ticket and its acknowledgment work together; finish draft |
| Active draft + repeated `/report` | Repeat current question; preserve answers; refresh inactivity deadline under Section 7 |
| Active draft + `/cancel` | Cancel immediately; create no ticket; reply `Laporan dibatalkan.`; suppress pending prompts/timeout notice |
| Idle + `/cancel` | Explain there is no active report; create nothing |
| Idle + ordinary text/unsupported content | Provide command guidance; create no draft or ticket |
| Unknown command | Explain supported commands; do not treat it as an answer |
| Expired draft + ordinary answer | Do not reuse it; explain restart is required |
| Expired draft + new standalone `/report` | Start a fresh draft without old answers |

Commands are trimmed and matched without case sensitivity. Command recognition takes priority over storing text answers. A combined command such as `/report printer rusak` receives guidance to send the standalone command.

To correct an unfinished answer, use `/cancel` followed by `/report`. The new draft starts empty. Correction after submission uses action entries, not edits to the original report.

### 6.2 Content handling during an active draft

| Content | Behavior |
| --- | --- |
| Nonempty text within limit | Use as the current answer |
| Image with nonempty caption | Use caption only; do not fetch/store image |
| Image without usable caption | Request text; preserve current question |
| Audio/voice, video, document, sticker, shared map location, or other unsupported message | Request typed text; preserve current question |
| Reaction-only event | Do not use as an answer or generate a reaction reply loop |
| Blank/whitespace-only or oversized answer | Explain the requirement; preserve current question |

Selected text limits: 2,000 characters for each problem/location answer and 4,000 for action details. Limits apply after trimming. Do not silently truncate. If a long summary needs multiple outgoing messages, split it without losing stored text.

Image captions are user-entered text alongside an image, not text recognized inside it. Caption text can answer a question but cannot execute commands. No text interpretation, semantic room validation, or diagnosis is required.

**Known demo limitation:** if a reporter splits the problem into two messages, the second may become the location. Prompts request one message per answer. Include this scenario in the real-conversation check and document the limitation; do not silently add AI or another confirmation question.

Registration checks precede every reply and state transition. Unknown/inactive senders stay silent regardless of content.

## 7. Inactivity, failures, and competing messages

### 7.1 Deadline rule

**Latest owner decision:** measure 10 minutes from the latest new user-origin message during an active conversation, not from a bot response or its delivery.

- Start with the `/report` message timestamp supplied by the verified integration.
- A later new user message received while the draft is active refreshes activity, even if it is a repeated command, unsupported content, or invalid answer. It need not advance the question.
- This replaces the earlier rule that repeated commands/unsupported content did not extend the deadline.
- Bot messages, provider status callbacks, duplicate webhook deliveries, and demonstrably older events do not refresh activity.
- `/cancel` ends the draft instead of extending it. Idle messages do not create a timer.
- Record both the provider's user-message timestamp and the backend receipt/admission time. The integration spike must verify the payload field and its meaning; do not infer sent time from bot delivery events.
- Set the deadline to the latest accepted user-message time plus 10 minutes. An older timestamp cannot move it backward. An already expired draft cannot be revived by a delayed event.
- If a question fails to send, the timer still runs. A failed outgoing call does not undo the saved question state.

A newly delivered but already older-than-10-minutes `/report` must not start a live session. Give restart guidance when possible.

### 7.2 Selected race rule

Use one database-backed arbitration point for incoming messages and timeout work for the same reporter/session. Only one operation may change that session at a time.

| Outcome at the serialized check | Required behavior |
| --- | --- |
| Fresh message is admitted before the current deadline while the draft is active | Apply the message, refresh/finish the draft, and invalidate the old timeout work |
| Timeout reaches a due active draft first | Mark it expired; a later answer cannot revive it |
| Message reaches the check at or after the deadline, even if the timer worker is late | Expire the draft first; do not accept the answer into it |
| Exact deadline tie | Expiration wins |
| Old timeout runs after newer activity, completion, cancellation, or a replacement draft | No state change or stale cancellation notice |

Here, “arrives first” means reaches the backend's serialized database check, not the timestamp displayed on a phone. Network or processing delays can cause a message sent earlier to arrive too late; the user then restarts. There is no grace period in release one.

The database deadline is authoritative; stopping an in-memory timer alone is insufficient. Persist enough session identity/version information to reject stale work after restart. The Go worker must preserve the same serialized database boundary and deadline behavior.

### 7.3 Expiration and error notice

When expiration wins, invalidate the draft without creating a ticket and automatically queue:

> Sesi laporan dibatalkan karena tidak ada aktivitas selama 10 menit atau terjadi kendala sistem. Laporan belum dibuat. Kirim /report untuk memulai kembali.

Use the same general wording when a known unrecoverable draft-processing error explicitly cancels an unsubmitted draft. Log the actual internal reason separately.

Send only to a reporter still authorized at dispatch. Suppress unsent work for cancelled/replaced sessions or changed/deleted numbers. Immediately before dispatch, check that the notice is still applicable.

A failed notice does not revive the draft. A provider-accepted message already in flight cannot be recalled; do not promise perfect delivery ordering or exactly-once outgoing delivery. Never queue an additional notice merely because the same timeout work is repeated.

### 7.4 Recovery boundaries

- If a question cannot be sent, retry it only while it remains the current question on the same live draft.
- If incoming storage fails, do not falsely acknowledge durable acceptance; allow provider retry where supported.
- Commit a submitted ticket and its final acknowledgment work together. If acknowledgment delivery later fails, retain the ticket and retry applicable work.
- Never send “Laporan belum dibuat” when a ticket has already been committed.
- A restart preserves deadlines and accepted answers. Expired drafts remain expired; recovered jobs must recheck authorization, state, and applicability.
- If the database or provider is unavailable, sending an immediate notice may be impossible. Record/recover the failure when service returns; do not claim a message was delivered.

## 8. Reporter administration and historical identity

The authenticated admin can create, list/view, update, deactivate/reactivate, and delete reporter records.

Registration requires a nonempty department name and valid normalized phone number. Reject duplicate existing numbers. Multiple distinct reporter records can have the same department label; they never share a draft merely because the labels match.

Preserve the existing portal extension's reporter credential provisioning and update behavior, including normalized unique usernames, password validation, session revocation, and unprovisioned legacy reporters. Read the actual reporter schemas and extension document before porting these operations; the original two-field registration description is not the complete current API contract.

A phone-number change keeps the user ID and ticket associations, cancels the active draft, and suppresses its pending outgoing work. The new number starts fresh. The old number loses authorization unless separately registered to a different reporter.

Deletion or deactivation also cancels any live draft and suppresses pending draft-related replies/notices. Deletion must not delete submitted tickets or their actions.

Each submitted ticket stores the department label as it existed at submission. Later renaming/deleting a reporter never rewrites that snapshot. After physical user deletion, the ticket remains retrievable without joining a live user record; the technical design defines the nullable association.

User and number changes take effect at their committed database boundary. In-flight messages already accepted by the provider cannot be recalled.

## 9. Tickets, actions, and resolution

### 9.1 Ticket lifecycle

| Operation | Starting status | Result |
| --- | --- | --- |
| Submit complete report | No ticket | Open |
| Add first ordinary work action | Open | In progress |
| Add another ordinary action | In progress | In progress |
| Resolve with new final action | Open or In progress | Resolved |
| Reopen or resolve again | Resolved | Reject |
| Delete ordinary action(s) | Any existing status | Keep status unchanged |

Both `Open → In progress → Resolved` and `Open → Resolved` are allowed. An ordinary action and its automatic first status change save together. Resolution and its new final action save together. Failure leaves neither partial change committed.

A returning problem needs a new report. The original ticket remains available. Ticket deletion and editing original problem/location fields are excluded.

### 9.2 Action rules

- Actions live in a separate table linked to the ticket. Each ticket can have multiple entries.
- Require nonempty trimmed details on creation and editing; reject oversized or blank details.
- Record creator and creation time; record last editor and update time on edits. Display chronologically with a stable tie-breaker.
- Ordinary actions may be edited or deleted through protected requests.
- Block all new action entries after a ticket becomes Resolved. Existing ordinary entries remain editable/deletable.
- Exactly one final resolution action belongs to a Resolved ticket. It cannot be deleted, moved to another ticket, or converted into an ordinary action.
- Final details can be corrected but cannot become blank. Such edits keep the ticket Resolved.
- Deleting all ordinary actions does not return an In progress ticket to Open.
- Action history is mutable; it is not an immutable audit log. A separate edit/delete audit trail is future work.
- Corrections to the original problem/location belong in action details and do not overwrite the original report.

The admin must submit a new final description containing the fix and how it was checked. Existing work notes alone cannot resolve a ticket. The system checks presence/length, not whether a human's claimed fix is true.

Reject a second or concurrent resolution attempt once the first succeeds. It must create no extra final action, reverse no status, and send no WhatsApp notification. Selected behavior: return a conflict response rather than pretending to create another resolution.

## 10. Admin access and API behavior

One admin logs in with configured credentials and receives a bearer token. All administrative reporter, ticket, and action endpoints require a valid unexpired admin token. Login, the verified WhatsApp webhook, and the existing reporter portal use their own access rules; portal endpoints use reporter cookies rather than the admin token.

Selected product defaults:

- Username/password login, pre-created by a one-time setup command.
- Token lifetime: one hour; log in again after expiration.
- No public signup, refresh-token flow, or password-recovery feature for the demo.
- Lists have pagination; tickets support status filtering.
- Ticket detail includes the department snapshot and linked action entries.
- Invalid/missing records, invalid input, unauthorized calls, and invalid lifecycle operations return clear errors without partial changes.
- Ordinary actions cannot change ticket ownership, action type, or status through an edit request.

API paths, token storage, password hashing, and transaction implementation belong in the technical design.

### Existing frontend compatibility (migration requirement)

- Preserve `/api/portal/auth/login`, `/auth/me`, `/auth/logout`, `/tickets`, and `/tickets/:id` under the `/api/portal` prefix, with their existing methods, request/response shapes, HTTP status codes, and authorization rules.
- Preserve the `tuntashq_reporter` HttpOnly cookie, one-hour session, `/api/portal` path, SameSite Strict behavior, production Secure flag, and exact-origin plus `X-TuntasHQ-Request: 1` checks for login/logout.
- Preserve cookie-based frontend sessions separately from bearer-token admin sessions. Do not move reporter tokens to browser storage or JSON responses.
- Keep shared read-only ticket visibility across departments and the current safe response-field allowlist. Do not silently restrict history to the logged-in reporter or expose administrative/internal fields.
- Keep the Vite same-origin `/api` proxy working against `127.0.0.1:3000`, with `PORTAL_ORIGIN=http://localhost:5173` by default. Preserve JSON field casing, status strings, UTC timestamp serialization, nullability, pagination/search/filter behavior, and 204 logout behavior.
- Prefer preserving frontend source unchanged. Any unavoidable frontend/config adjustment must be minimal, explained, and verified against the Go API. Node remains needed for frontend tooling.

## 11. Data and reliability requirements

| Record | Required information |
| --- | --- |
| Admin | Stable ID, username, password hash |
| Reporter | Stable ID, department label, normalized editable number, active flag, creation/update time |
| Reporting session | Reporter/number binding, state, saved answers, latest user-message time, deadline, version/generation, terminal outcome |
| Ticket | Stable ID, unique reference, nullable reporter association after deletion, department snapshot, original problem/location, status, creation/update/resolution time |
| Ticket action | ID, ticket ID, ordinary/final type, details, creator/time and last editor/time |
| Incoming event | Provider message ID, authorized reporter/session binding where applicable, provider time, backend time, outcome |
| Outgoing work | Recipient binding, message purpose, session/ticket association, applicability guard, attempts and delivery/failure state |
| Admin session | Hashed bearer-token record, admin ID, expiration |
| Reporter portal session | Existing hashed opaque-token/session record, reporter association, expiration and revocation behavior |

Select PostgreSQL constraints and transactions to enforce one active draft per reporter, one ticket per submitted draft, unique incoming IDs, and one final action per resolved ticket. A separate status-history table is deferred; ticket timestamps and action records meet the demo requirement.

Retain the existing database, SQL migration filenames/checksums/ledger, IDs, relationships, credential encodings, token digests, session data, and pending outbox records during language migration. Do not reset data, rewrite applied migration files, or require password resets to make the rewrite work. Use additive compatible migrations only if necessary and document rollback/cutover. Never run both backends' workers against the same live queue during cutover.

Validate webhook authenticity. Do not store media, credentials in logs, or unknown senders' report content. Use operational identifiers and error summaries for troubleshooting.

Data retained for the demo must survive restarts. Keep a local database backup/export procedure and verify one restore before claiming recovery. No automatic ticket cleanup in release one. Retention policy for real institutional data is future work.

## 12. One-SIM integration and evidence plan

**Selected solution:** use Meta's provided test number as the bot endpoint and the owner's existing personal WhatsApp as the reporter. Register the personal number as an allowed test recipient in Meta's test setup, not as the API's sender number.

Do not convert, migrate, deregister, or register the owner's personal number as a business API sender. If onboarding presents that requirement, stop that path and verify the test setup.

Two independent access lists must be understood:

| List | Purpose |
| --- | --- |
| Meta test recipients | Controls the test environment's permitted destinations |
| TuntasHQ reporter database | Controls who the application processes/replies to |

For a real unknown-sender check using one SIM, leave the personal number allowed in Meta but absent/inactive in TuntasHQ. Send `/report` and verify no bot reply/draft/ticket. Register/activate the same number through Postman and repeat to prove authorized processing.

Multiple-number/department and cross-reporter isolation tests can use synthetic integration events in automated checks. Label them simulated; a second real personal number is not required to finish the demo.

The first milestone must verify real incoming messages, outgoing replies, event IDs/timestamps, captions, and webhook verification. Meta's developer hub advertises test numbers and sandbox resources; actual access and account-specific behavior remain to be proven. [Official developer hub](https://whatsappbusiness.com/developers/developer-hub/).

If onboarding is blocked, develop against captured/synthetic events and document that the real WhatsApp gate remains incomplete. A production number or institutional rollout is not the fallback requirement.

## 13. Acceptance checks

Run targeted automated checks for state/data integrity and a real WhatsApp/Postman walkthrough. Simulated provider events must be identified as such.

| ID | Scenario | Expected result |
| --- | --- | --- |
| A01 | Owner uses Meta test setup | Personal WhatsApp unchanged; real messages reach backend and replies reach phone |
| A02 | Personal number is Meta-allowed but absent/inactive in TuntasHQ | No bot reply, draft, or ticket |
| A03 | Admin logs in and calls protected API | Valid token works; missing/invalid/expired token is rejected |
| A04 | Admin creates/reads/updates/deletes reporters | Valid changes persist; invalid/duplicate numbers and unauthorized calls fail |
| A05 | Two records share department label | Distinct IDs, number authorization, conversations, and ticket links |
| A06 | Complete two-answer conversation | Exactly one Open ticket with reference, answers, user association, and department snapshot |
| A07 | Image caption versus image-only/audio/other input | Caption can answer; unsupported content never advances or downloads media |
| A08 | Blank/oversized answer | Reject without advancing or silently truncating |
| A09 | Repeated standalone command or unsupported new message on live draft | Preserve answers/question; refresh deadline from latest user-message time |
| A10 | Duplicate or older incoming event | No repeat transition/ticket or activity extension |
| A11 | `/cancel`, followed by new `/report` | Cancel old draft, suppress its unsent work, and start empty |
| A12 | No activity after `/report` or problem answer for 10 minutes | Expire without ticket and automatically attempt general cancellation notice |
| A13 | Prompt failed to send | Deadline continues; expiry can cancel draft with general wording |
| A14 | Message wins serialized check before deadline | Apply input; old timeout cannot expire refreshed/completed draft |
| A15 | Timeout wins or exact deadline reached before admission | Late answer cannot resume; new `/report` required |
| A16 | Old timer runs after cancel/completion/replacement/activity | No stale state change or newly dispatched stale notice |
| A17 | Backend restarts | Recover live drafts/jobs with original deadlines; never reset them from restart time |
| A18 | Outgoing notice fails | Draft remains expired; failure visible; no ticket |
| A19 | Ticket transaction fails | No partial ticket/completed draft or false success reply |
| A20 | Ticket saved; acknowledgment fails | Ticket stays retrievable; recovery does not create another ticket or send “not created” |
| A21 | Reporter changes number during draft | Cancel draft/unsent work; same ID/history; new number must restart |
| A22 | Reporter deleted/deactivated during draft | Revoke access, cancel draft and unsent work; preserve submitted tickets/actions |
| A23 | Reporter renamed/deleted after submission | Ticket detail retains original department snapshot without requiring reporter record |
| A24 | Add first ordinary action | Action and In progress transition save together |
| A25 | Add further ordinary actions | Preserve separate entries and In progress status |
| A26 | Resolve Open or In progress with new final details | One final action and Resolved status saved together; no WhatsApp completion notification |
| A27 | Resolve with blank details or fail midway | Reject/rollback; neither partial state nor final action persists |
| A28 | Repeat/concurrent resolution | One success maximum; conflict for later attempt; one final action |
| A29 | New action after resolution or reopen request | Reject; preserve ticket/final action |
| A30 | Edit/delete ordinary entries, including all of them | Only selected entries change; status does not change |
| A31 | Edit final entry with valid nonempty details | Correction saves; final role/link and Resolved status preserved |
| A32 | Delete/retype/move final entry or blank its details | Reject; original entry and status remain |
| A33 | Invalid action target, blank details, or unauthorized mutation | Clear error; no orphan entry, partial change, or unrelated modification |
| A34 | Edit submitted problem/location | Reject; corrections use action entries |
| A35 | Provider read/delivery callback | Delivery tracking only; no report input or timeout refresh |
| A36 | Restore demo database export | Saved reporter/ticket/action records recover; record what was restored |
| A37 | Problem split into multiple messages | Observe actual result and document known limitation without claiming automatic understanding |
| A38 | Existing admin/reporter password and unexpired sessions are used after Go cutover | Existing hash/token formats authenticate correctly without reseeding users or resetting credentials |
| A39 | Existing database is migrated/started by Go | Applied SQL filenames/checksums are recognized; records, references, sessions, drafts, and outbox data remain intact |
| A40 | Real React portal connects to Go | Login, session restoration, list/detail, search/filter/pagination, logout, and expiry/revocation handling work without mocked API responses |
| A41 | Cookie/origin protection and admin-versus-reporter separation are checked | Preserve existing allow/deny behavior and response-field restrictions |
| A42 | Legacy/new backend responses are compared on equivalent disposable fixtures | Preserve HTTP contracts, status codes, JSON types/keys/nulls/timestamps, and cookie behavior |
| A43 | Go worker replaces the Node worker | One active worker runtime per queue; pending work recovers without lost state, duplicate ticket creation, or stale draft revival |

## 14. Delivery sequence

| Milestone | Observable exit evidence |
| --- | --- |
| 1. Real integration gate | Real incoming/outgoing test-number exchange; personal account unchanged; captured message ID/time/type evidence |
| 2. Auth and reporter control | Postman login, CRUD, and one-SIM authorized/unauthorized checks |
| 3. Reporting slice | Real two-question report creates a saved ticket; caption/text handling and acknowledgment demonstrated |
| 4. Reliability | Cancellation, latest-message deadline, race/duplicate/restart/failure checks pass |
| 5. Ticket handling and demo | Multiple actions, protected edits/deletes, both resolution paths, retained history, and complete Postman collection |

Migration sequence: inventory and capture current contracts; implement Go alongside the existing source using an isolated test database; prove data/auth/API parity; connect the existing frontend to Go and verify real flows; then switch runtime commands, workers, CI, and documentation. Retire Node backend code only after parity evidence is available. Keep Node-based frontend tooling.

No dates are promised. Finish each observable milestone before adding future features. A real integration blocker must be recorded rather than hidden behind mocked checks.

## 15. Future phases and remaining evidence

Future admin dashboard: present administrative API workflows visually, plus separately scoped manual ticket creation and administration. The existing reporter portal is preserved now, not deferred.

Future reporting/documents: define specific report types, recommendation-letter templates, approval authority, and required inputs before implementation.

Before real institutional use, revisit number ownership, consent/retention, backup objectives, availability, operating cost, user onboarding, real completion/adoption metrics, assignment, and escalation. None is a personal-demo release gate.

Remaining uncertainty is implementation evidence, not another feature interview:

- Meta test setup works for this account and the owner's number.
- Captured timestamp semantics support the chosen sent-time deadline mapping.
- Real caption/unsupported-message handling matches the adapter.
- Race, atomicity, duplicate, and recovery checks demonstrate the specified behavior.
- The owner reviews the selected defaults and edits any that do not match the intended demo.
- Go runtime parity and actual frontend-to-Go behavior are demonstrated; these documentation changes alone do not establish rewrite completion.

## 16. Revision note

Version 0.24 consolidates the v0.23 interview draft, applies the latest user-message-based timeout rule, chooses a deterministic timeout race policy, closes action-validation/resolution gaps, and separates technical design from release-one product behavior. Earlier confirmed decisions remain in force except the explicitly superseded “unsupported/repeated messages do not extend expiry” rule.

Version 0.25 (19 November 2026) replaces the backend plan with Go and requires preservation of the existing React/Vite reporter portal, HTTP/auth contracts, database/migration history, and operational behavior. It authorizes the migration specification, not a claim that source code has already been rewritten.
