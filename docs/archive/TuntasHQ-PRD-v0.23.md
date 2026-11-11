# TuntasHQ — Product Requirements Document

Version: 0.23  
Status: Draft for owner review  
Date: 11 November 2026  
Product owner: Arjun Dwi Bastian

## How to edit this document

This PRD describes the intended product behavior before implementation. It does not claim that any integration or feature has been built or tested.

Labels distinguish your requirements from suggestions:

- **Confirmed:** explicitly requested by the product owner.
- **Proposed:** a recommended default that the owner can change.
- **Open:** a decision that still needs an answer.
- **Future:** outside the first release.

Edit the product behavior first, then update the requirements and acceptance criteria to match. Database schema, API contracts, folder structure, and deployment commands belong in a separate technical design.

## 1. Product summary

TuntasHQ is an IT support reporting system that lets registered users submit problems through a short WhatsApp conversation. A Node.js backend written in TypeScript checks the sender's registration, collects the problem and location in sequence, and records the completed report as a ticket.

The first release is a personal demo focused on WhatsApp intake and a login-token-protected API operated through Postman. Later releases may add a dashboard for managing tickets, producing reports, preparing recommendation letters, and supporting other IT support administration.

## 2. Background and problem

The product owner previously worked in university IT support. Administrators and lecturers sometimes reported problems directly through WhatsApp because it was faster and simpler than the provided reporting website.

This created additional work for technicians, who had to copy those messages into the reporting system. Some reports were forgotten before they were entered, leaving an incomplete record of support requests and work performed.

TuntasHQ should preserve the convenience of WhatsApp while making report capture consistent.

## 3. Goals and success measures

### 3.1 Goals

1. Let registered users submit a report without opening a website.
2. Collect exactly two answers: the problem and its location.
3. Record completed reports without technician re-entry.
4. Process conversations only for numbers registered in the backend database.
5. Give technicians access to recorded work through a minimal operational interface.

### 3.2 Proposed success measures

| Measure | Definition | Initial target |
| --- | --- | --- |
| Completion rate | Completed reports divided by started reporting sessions during a defined pilot period | Establish a baseline during pilot; target is open |
| Completion time | Time between accepting `/report` and saving a completed ticket | Observe during pilot; target is open |
| Manual re-entry | Completed bot reports that a technician must copy into the ticket store | Zero for supported successful flows |
| Duplicate processing | Extra tickets created by processing the same incoming message more than once | Zero in release acceptance checks |
| Unauthorized processing | Unknown or inactive senders receiving bot replies or creating reports | Zero in release acceptance checks |

These are planned measures, not observed results. Pilot completion/adoption measures are deferred beyond release one. Release-one success means the owner completes a real WhatsApp reporting conversation, obtains a login token, and retrieves the saved ticket through the protected API in Postman. Missing or invalid tokens must be denied access.

## 4. Users and operating assumptions

| User | Need | MVP access |
| --- | --- | --- |
| Registered reporter | Report an IT problem quickly | WhatsApp reporting conversation |
| IT technician | Find recorded problems and track work | Proposed authenticated operational API |
| Registration administrator (the single admin) | Control who can use the service | Confirmed protected Postman API for reporter-number CRUD |

**Confirmed:** reporter numbers must already exist in the backend database.

**Confirmed:** the admin creates, lists/views, updates, and deletes reporter user records through login-token-protected API requests in Postman. Each user has a stable user ID and an editable phone number. Tickets link to the user ID rather than using the phone number as identity. Changing a number preserves that user's existing ticket links. Deleting a user must preserve their tickets and associated action history.

**Confirmed:** a reporter's display name is their department name, not a personal name. Store a snapshot of that department name on each ticket at submission so historical tickets retain it even after the reporter user is deleted. Personal names are not required for reporter registration. One department may have multiple registered WhatsApp numbers, represented by distinct reporter users with their own stable user IDs. Department name is not a unique reporter identifier.

**Proposed:** the first deployment serves one institution. Technician and registration administrator duties may initially belong to the same person.

**Proposed:** Indonesian is the initial bot language. Users may describe problems in their own words; the system does not translate or diagnose them.

**Confirmed:** release one is a personal demo only. University deployment, staff onboarding, and institutional pilot targets are outside release one.

## 5. Scope

### 5.1 Confirmed first-phase scope

- Reporting through WhatsApp connected to a Node.js backend written in TypeScript.
- A command such as `/report` starts the reporting flow.
- Two sequential questions: problem first, location second.
- Text answers are processed.
- Images are ignored; accompanying caption text can be used as the answer.
- Voice and other unsupported input do not become answers; the bot requests text instead.
- Unregistered numbers are ignored.
- A Postman-operated API with a required login token for ticket access; no frontend in release one.
- Admin ticket resolution and multiple action entries per ticket, stored in a separate linked table.
- Admin CRUD for database-backed reporter-number registrations through the protected Postman API.
- `/cancel` immediately cancels an active unfinished report, creates no ticket, and stops its pending expiration notice.
- Repeating `/report` during an active draft repeats the current question while preserving answers and the original question deadline.

### 5.2 Proposed supporting MVP features

- A unique ticket reference and final acknowledgment.
- Persistent reporting drafts and conversation state.
- Duplicate-message protection.
- Active/inactive registration status.
- Detailed status-transition rules beyond confirmed ticket resolution.
- Ticket statuses and status history.
- Delivery/processing visibility sufficient to investigate failed report acknowledgments.

These support operating the first version; they are not owner-confirmed additions.

### 5.3 Outside the MVP

- A full web dashboard.
- Image storage, image recognition, OCR, or attachment analysis.
- Voice transcription or AI troubleshooting.
- Public self-registration.
- Group-chat reporting.
- Multiple simultaneous reporting drafts per sender.
- `/back` or in-conversation answer editing; correcting an unfinished report uses `/cancel` followed by `/report`.
- Reopening resolved tickets; a returning problem requires a new report.
- Editing a submitted ticket's original problem or location; record corrections in action entries instead.
- Automated technician assignment, SLA enforcement, or escalation.
- Reporter status commands and proactive progress notifications (automatic draft-expiration notices are included).
- Generated formal reports or recommendation letters.
- Multiple institutions and external system integrations.

## 6. Main reporting journey

The example below uses `/report` as the proposed exact command.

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

The example reference is illustrative; its exact format remains open.

**Proposed:** the location answer submits the report immediately. There is no third confirmation question. The acknowledgment confirms successful storage, not technician assignment, resolution, or a promised response time.

**Confirmed:** a conversation that receives no problem answer after `/report`, or no location answer after the problem, becomes invalid after 10 minutes without the expected answer. It must not create a ticket. Active incomplete conversations are drafts, separate from submitted tickets.

## 7. Conversation rules

### 7.1 States

| State | Meaning | Expected next input |
| --- | --- | --- |
| Idle | No active reporting draft | `/report` |
| Waiting for problem | Reporting has started | Problem description |
| Waiting for location | Problem has been saved in the draft | Building/room description |

After saving a completed ticket, return the sender to Idle. Cancellation or expiration also returns the sender to Idle.

### 7.2 Command behavior

**Confirmed:** `/cancel` during an active draft immediately cancels it, returns the reporter to Idle, creates no ticket, and replies `Laporan dibatalkan.` Its pending expiration notice must not be sent. This does not delete or cancel tickets that were already submitted.

**Confirmed:** to correct an answer before submission, the reporter cancels the active draft and starts again with `/report`. Release one does not include `/back` or editing a previous answer within the active flow. The new draft must not reuse answers from the cancelled draft.

Other command behaviors below remain proposed unless separately confirmed.

| Situation | Behavior |
| --- | --- |
| `/report` while Idle | Create a draft and ask for the problem |
| `/report` during an active draft | Repeat the current question; preserve existing answers and the original question deadline (confirmed) |
| `/cancel` during an active draft | Immediately cancel the draft, suppress its pending timeout notice, and reply `Laporan dibatalkan.` (confirmed) |
| `/cancel` while Idle | Explain that there is no active report |
| Ordinary text while Idle | Explain that `/report` starts a report; create no ticket |
| Unknown slash command | Show supported commands and preserve the current state |

Trim surrounding whitespace and match command names without case sensitivity. Commands are recognized before ordinary answers, so `/cancel` cannot accidentally become a location.

**Proposed:** accept only a standalone command. `/report printer rusak` receives guidance to send `/report` first; it does not silently extract an answer.

### 7.3 Input handling

The registration check takes precedence over every reply below.

| Input | Behavior for a registered sender answering a question |
| --- | --- |
| Nonempty text | Use it as the current answer |
| Image with nonempty caption | Use the caption as the current answer; do not download or store the image |
| Image without usable caption | Request a text answer; do not advance |
| Voice/audio | Request a text answer; do not transcribe or advance |
| Video, document, sticker, reaction, or other unsupported content | Do not use it as an answer; provide text guidance where appropriate without changing state |
| Shared map location | Ask for a typed building/room description; do not advance |
| Empty/whitespace-only text | Repeat the current question; do not advance |

Caption text means text entered alongside the image, not text visible inside the image itself.

**Proposed:** cap each answer at 2,000 characters after trimming. Longer answers receive an explanation and keep the current state. Confirm this limit during technical design against provider limits and actual user needs.

The backend should not attempt to judge whether a problem is real or whether a room exists. For the MVP, validation checks input shape and length, not meaning.

**Proposed:** caption text can answer a question but does not trigger commands; starting or cancelling requires a plain text command.

### 7.4 Timing and interrupted conversations

- Store draft answers and state so they survive application restarts.
- Confirmed timeout: 10 minutes waiting for an answer at either question. Start the first deadline when `/report` is accepted; start a fresh 10-minute deadline when the problem answer is accepted and the flow advances to location. This timing anchor is the working interpretation of the owner's rule; prompt-delivery timing remains a technical-design consideration.
- Unsupported messages and repeated commands do not extend expiry.
- Check expiry before interpreting the next incoming answer.
- On a message to an expired draft, explain that it expired and ask the reporter to start again; do not use that message as a location.
- A new standalone `/report` after expiry can start a fresh draft immediately.
- Send an automatic expiration notice when a draft reaches its 10-minute deadline without the expected answer. Do not send pre-expiration reminders in the MVP.
- Expiration is enforced by the Node.js/TypeScript backend, not a WhatsApp session setting. A draft is invalid once its stored deadline is reached, even if a cleanup worker has not marked it expired yet. Invalid drafts cannot resume or submit tickets.
- Confirmed expiration notice: automatically tell the registered reporter that the conversation expired and that `/report` starts again. Proposed wording: `Sesi laporan berakhir karena tidak ada jawaban selama 10 menit. Laporan belum dibuat. Kirim /report untuk memulai kembali.`
- Invalidating the draft must not depend on successful notice delivery. Track failed notice attempts; failure must not revive the draft or create a ticket.
- Before scheduling/sending the notice, verify the draft is still the expired conversation being notified and the reporter remains authorized. Do not send a stale timeout notice for a completed/cancelled draft or after a replacement reporting session has begun.
- The backend must schedule expiration processing independently of incoming messages. The stored deadline remains authoritative after a restart. Attempt notices at the deadline during normal operation; delivery timing depends on application/provider availability, and recovery must avoid stale notices.

**Known limitation:** each accepted message answers one question. If a user splits the problem into two consecutive messages, the second could be interpreted as the location. Prompts must ask for one message per answer. Test this during pilot before adding batching or extra confirmation steps.

## 8. Functional requirements

| ID | Requirement | Basis |
| --- | --- | --- |
| FR-01 | Check the sender against registered numbers before conversation processing or bot replies | Confirmed |
| FR-02 | Unknown senders receive no bot reply and create no draft or ticket | Confirmed |
| FR-03 | Start the flow through a report command | Confirmed; exact `/report` spelling proposed |
| FR-04 | Ask for the problem, then the location, in separate turns | Confirmed |
| FR-05 | Accept text answers and image caption text without processing the image | Confirmed |
| FR-06 | Reject unsupported answer types with text guidance and preserve the current question | Confirmed |
| FR-07 | Persist a completed report with its reporter, problem, location, and creation time | Required to fulfill reporting goal |
| FR-08 | Assign a unique ticket reference and acknowledge only after successful storage | Proposed |
| FR-09 | Persist incomplete reporting conversations as drafts, separate from completed tickets | Confirmed; one active draft per sender proposed |
| FR-10 | Invalidate the draft after 10 minutes without the expected problem or location answer, without creating a ticket; allow immediate cancellation through `/cancel` with an acknowledgment and no pending timeout notice | Confirmed |
| FR-11 | Reprocessing the same provider message must not create another ticket or advance another step | Proposed reliability requirement |
| FR-12 | Support deactivating a registered number; inactive numbers behave like unknown numbers | Proposed |
| FR-13 | Allow authenticated operators to list and view completed tickets through an API in Postman, using a required login token | Confirmed |
| FR-14 | Allow the authenticated admin to resolve tickets and add multiple work/action entries per ticket in a separate linked table; resolution must include a new nonempty final action description | Confirmed; exact status-transition rules open |
| FR-15 | Record status change time and acting technician | Proposed |
| FR-16 | Provide login for one pre-created admin account, issue a token for protected ticket API access, and reject missing or invalid tokens | Confirmed; credential format and token mechanism open |
| FR-17 | Retrieve multiple action entries associated with a ticket; creating a new entry does not overwrite existing entries, while explicit admin edit/delete operations are supported | Confirmed; presentation order proposed chronological |
| FR-18 | Allow the single authenticated admin to create, list/view, update, and delete database-backed reporter users with stable user IDs and editable phone numbers | Confirmed |
| FR-19 | Link tickets to stable reporter user IDs; changing a user's phone number preserves existing ticket associations | Confirmed |
| FR-20 | Deleting a reporter user revokes their reporting access but preserves existing tickets and associated action history | Confirmed; exact deletion mechanism open |
| FR-21 | Use department names instead of personal names for reporters and snapshot the department name on each submitted ticket; retain that snapshot after user deletion | Confirmed |
| FR-22 | Allow multiple distinct registered reporter users/numbers to share a department name; keep their identities and reporting conversations separate | Confirmed |
| FR-23 | Automatically send an expiration notice when an unanswered reporting draft reaches its 10-minute deadline; expired drafts remain invalid even if notification fails | Confirmed |
| FR-24 | Adding the first non-resolution action to an Open ticket automatically changes it to In progress; persist the action and status change together | Confirmed |
| FR-25 | Keep Resolved tickets closed; a returning problem must be submitted as a new report while the old ticket and its actions remain available as history | Confirmed |
| FR-26 | Do not send a WhatsApp notification when a ticket is resolved; expose resolution status and action details through the protected API | Confirmed |
| FR-27 | Allow direct Open-to-Resolved resolution with a new required final action; no preliminary progress action is required | Confirmed |
| FR-28 | On repeated `/report` during an active draft, repeat the current question without clearing answers, replacing the draft, or extending its deadline | Confirmed |
| FR-29 | Changing a reporter's phone number cancels their active draft and suppresses its pending expiration notice; the new number must start a fresh `/report` | Confirmed |
| FR-30 | Allow the authenticated admin to edit and delete saved ordinary action entries through the protected API; a final resolution entry may be edited to nonempty details but cannot be deleted | Confirmed |
| FR-31 | Deleting ordinary action entries, including all such entries, does not change the ticket's status or reverse In progress to Open | Confirmed |
| FR-32 | Keep a submitted ticket's original problem and location read-only for both reporters and admin; record corrections in action entries rather than changing those original fields | Confirmed |

For FR-01 and FR-12, recheck eligibility on every incoming message. A user removed or deactivated midway through a draft must not continue submitting it.

Unknown senders' message bodies and media must not be stored as reports or conversation drafts. Minimal operational metadata, if retained, requires an explicit retention decision.

## 9. Technician workflow

**Confirmed:** release one uses a login-token-protected API operated through Postman. There is no frontend. The owner logs in, obtains a token, and uses it to list and view tickets saved through WhatsApp.

**Confirmed:** the admin can resolve tickets and record multiple work/action entries for each ticket through the protected API. Actions belong in a separate table linked to the ticket. Creating a new entry preserves other entries; the admin may explicitly edit or delete ordinary saved entries through protected requests. The history is therefore mutable, not an immutable audit log.

**Confirmed:** the final resolution entry cannot be deleted. The admin may correct its details, but missing or whitespace-only details must be rejected. An edit must preserve its association with the resolved ticket and its final-resolution role; editing or deleting another entry cannot bypass this protection. The ticket remains Resolved after a valid correction.

The technician can:

1. List completed tickets, newest first, with pagination and status filtering.
2. View a ticket's reporter, problem, location, creation time, current status, and history.
3. Add multiple action entries describing investigation, work performed, and verification results as applicable. The first non-resolution action automatically moves an Open ticket to In progress; later ordinary action entries keep it In progress.
4. Resolve an Open or In progress ticket with a new final action description. Both `Open → In progress → Resolved` and `Open → Resolved` are supported. A direct resolution does not require a preliminary progress entry or an intermediate In progress transition.

**Confirmed:** resolving a ticket requires a new nonempty final action description explaining the fix and how it was checked. Create this as a new linked action entry while marking the ticket Resolved; an existing action alone is insufficient. Preserve all earlier entries. Saving the final action and changing status must succeed together or neither change may persist.

**Confirmed:** submitted tickets begin as Open. Adding the first non-resolution action saves both that action and the In progress status together; failure must persist neither change. No separate start-work status request is required.

**Confirmed:** Resolved tickets cannot be reopened in release one. If the same problem returns, the reporter starts a new `/report` conversation and submits a new ticket. The old ticket and its action history remain available.

**Confirmed:** deleting an ordinary action does not change ticket status, even when it removes the first or last remaining ordinary action. An In progress ticket remains In progress after all ordinary actions are removed. A Resolved ticket remains Resolved, and its final resolution entry stays protected.

**Confirmed:** the original problem and location on a submitted ticket cannot be edited by the admin or reporter in release one. Corrections belong in linked action entries; those corrections do not overwrite the original report.

**Proposed:** assignment and ticket deletion are outside the first workflow. Actor/time metadata remains subject to review. The confirmed forward status paths are described above; reverse transitions are not part of the proposed workflow.

**Confirmed:** resolving a ticket sends no WhatsApp completion notification in release one. Resolution status and final action details remain available through the protected API in Postman. This does not affect report acknowledgments or automatic draft-expiration notices.

**Confirmed:** release one has one pre-created admin account. Public admin-account registration, multiple-admin support, and admin-account-management screens/endpoints are outside release one. Protected reporter-number management is included and is separate from admin-account management.

**Confirmed:** reporter-number registrations are managed by that admin through protected Postman API requests, with changes persisted in the database. Users cannot register themselves through WhatsApp.

**Confirmed:** changing a reporter's phone number changes contact/authorization data on the same user record, not the user's identity or existing tickets. The old number loses reporting access unless separately registered to another user. Deleting the user must not cascade-delete tickets or ticket actions, and tickets must remain retrievable when the reporter record no longer exists.

**Confirmed:** when the admin changes a reporter's phone number, cancel any active draft belonging to that user and suppress its pending expiration notice. Do not transfer the draft or its answers to the new number. Require a fresh `/report` from the new number. Previously submitted tickets retain their user-ID association and department-name snapshot. A stale timeout job must not send the old draft's notice to either number.

**Proposed validation:** normalize phone numbers consistently and reject duplicate registrations. An updated or removed number must not retain reporting permission because of stale conversation state. Deletion must not require keeping the reporter record; select an appropriate foreign-key strategy in technical design. Display the ticket's saved department-name snapshot when historical reporter identification is needed.

**Open:** admin credential format, secure initial-account setup, and token mechanism/lifetime. No public registration endpoint is required.

## 10. Data requirements

These are conceptual records, not a database schema.

| Record | Minimum information |
| --- | --- |
| Reporter user | Stable user ID, department name as the reporter display name, editable normalized phone number, active status; no personal name required |
| Reporting draft | Reporter identifier, current question, accepted problem/location answers, start/update time, expiry, lifecycle status |
| Ticket | Internal identifier, unique public reference, reporter user ID association, department-name snapshot at submission, problem, location, status, creation/update time; must remain available if its reporter user is deleted |
| Ticket action (separate linked table) | Action identifier, ticket identifier, work/action details; proposed metadata: acting admin identifier and creation time. One ticket can have multiple action records |
| Incoming message processing | Unique provider message identifier, processing outcome, received time, association with the authorized draft/ticket where applicable |
| Outgoing acknowledgment | Ticket association, send attempt state, provider identifier when available, failure information and retry state |
| Status history | Ticket identifier, prior/new status, acting technician identifier, timestamp |

**Proposed:** use PostgreSQL. Normalize phone numbers consistently for matching; decide the exact provider-to-internal mapping in technical design. Enforce unique registration per phone number in the single-institution MVP.

Store time consistently and display it in the institution's configured timezone; Asia/Jakarta is the proposed initial timezone.

Keep images and audio out of application storage for this release. Set explicit retention rules for completed tickets, drafts, message-processing records, and logs before a real pilot. The institution's policy and applicable requirements need separate review.

## 11. Reliability, access, and operations

### 11.1 Reliability

- A successful acknowledgment must refer to a ticket that has already been committed to storage.
- Draft completion and ticket creation must not leave a state that permits a duplicate ticket on retry.
- Preserve accepted incoming work before acknowledging successful receipt to the provider.
- Ignore provider delivery/read-status events as report input.
- Distinguish an outgoing API request being accepted from the acknowledgment actually being delivered.
- A failed acknowledgment must leave the saved ticket available to technicians.
- Retry recoverable failures without creating another ticket. Use the integration's permitted messaging rules when retrying delayed responses.
- Process messages for the same sender sequentially. Define handling of late/out-of-order events during technical design; they must not overwrite newer state silently.
- Proposed pilot recovery objective: restore saved tickets from a tested backup. Backup frequency and acceptable data loss remain open.

### 11.2 Access and privacy

- Verify incoming webhook authenticity before trusting the sender or message contents.
- Require authentication and technician authorization for operational ticket endpoints.
- Protect integration credentials outside source control.
- Avoid logging full report bodies, credentials, or unnecessary personal information.
- Treat a registered phone number as an approved messaging endpoint, not proof that a specific person currently controls it.
- Provide a way to deactivate lost, reassigned, or no-longer-authorized numbers.
- Tell pilot users that supported reports are recorded for IT support purposes and that image/audio content is not retained by TuntasHQ.

### 11.3 Operational visibility

Operators must be able to identify failed incoming processing, failed outgoing messages, and the ticket associated with an acknowledgment attempt. Define a practical review process for failures before pilot use.

Availability and response-time targets are open. Do not promise 24/7 support or a technician response deadline in bot copy without an institutional commitment.

## 12. Integration approach and dependencies

**Confirmed:** application runtime is Node.js and the backend language is TypeScript. This replaces the earlier Go plan.

**Proposed:** one Node.js/TypeScript application and PostgreSQL, with an official WhatsApp Business Platform integration. Framework and authentication library choices remain open. A full architecture decision is outside this PRD.

Before committing to a provider or pilot, validate:

- Test-number access and successful inbound/outbound messaging.
- Requirements for registering the support number and verifying ownership.
- Public HTTPS webhook hosting and request verification.
- Incoming text, caption, and unsupported-message payloads.
- Provider retries, delivery events, and ordering behavior.
- Current messaging windows, template requirements, limits, and applicable costs.
- Any restrictions relevant to the institution's intended use.

Reporters should use their existing WhatsApp accounts. The support number must use the integration's required business platform setup. Do not assume installing the WhatsApp Business mobile app alone provides a backend API.

Start integration experiments with a test number. A dedicated support number is the proposed pilot setup; reusing a personal account or relying on Business app/API coexistence requires a separate onboarding check.

Official starting references, to recheck during implementation:

- [WhatsApp developer hub](https://whatsappbusiness.com/developers/developer-hub/)
- [WhatsApp platform pricing](https://whatsappbusiness.com/products/platform-pricing/)

This document makes no promise about a free production tier, exact rates, account approval, or registration eligibility.

## 13. Acceptance criteria

| ID | Scenario | Expected result |
| --- | --- | --- |
| AC-01 | Active registered sender sends `/report` | Ask only the problem question and persist the active draft |
| AC-02 | Sender answers the problem | Save the problem and ask only the location question |
| AC-03 | Sender answers the location | Save exactly one Open ticket and return its reference and summary |
| AC-04 | Unknown sender sends a command, text, image, or voice note | No bot response, draft, or ticket |
| AC-05 | Inactive sender sends a message | Same behavior as unknown sender |
| AC-06 | Sender is deactivated during a draft | Their next message produces no reply or completed ticket |
| AC-07 | Active reporter sends voice while answering | Request text and remain on the same question |
| AC-08 | Active reporter sends an image with caption | Use only its caption as the answer; do not download or store the image |
| AC-09 | Active reporter sends an image without caption or whitespace-only text | Request usable text and preserve the current state |
| AC-10 | Same provider message is delivered more than once | No repeated state transition or duplicate ticket |
| AC-11 | Backend restarts after saving the problem | The next valid location answer completes the existing draft |
| AC-12 | Saving the completed ticket fails | No success acknowledgment; recover without losing the accepted report or creating duplicates |
| AC-13 | Ticket is saved but outgoing acknowledgment fails | Ticket remains visible; retry does not create another ticket |
| AC-14 | Sender repeats `/report` during a draft | Repeat the current question without erasing answers, creating a replacement draft, or changing the original question deadline |
| AC-15 | Authorized sender sends `/cancel` during a draft | Immediately cancel the draft, return to Idle, create no ticket, and reply `Laporan dibatalkan.`; suppress its pending timeout notice |
| AC-16 | Sender returns with ordinary text at or after a draft deadline | Do not resume the draft or create a ticket; proposed reply explains expiration and asks for a new `/report` |
| AC-17 | Registered sender sends text while Idle | Give command guidance; create no ticket |
| AC-18 | Unauthenticated caller accesses the technician API | Access denied |
| AC-19 | Admin resolves a ticket with a new nonempty final action description | Save a new linked final action and Resolved status together, preserving all earlier entries |
| AC-20 | Provider sends a delivery or read event | Update applicable delivery tracking; do not create a report or advance a draft |
| AC-21 | Owner completes login with valid configured credentials | Return a token usable for protected ticket API requests in Postman |
| AC-22 | Caller presents a missing or invalid login token | Deny protected ticket API access |
| AC-23 | Owner requests a saved ticket with a valid login token | Return its recorded problem, location, and ticket reference |
| AC-24 | Admin adds two action entries to one ticket | Both entries are stored separately with the same ticket association and are retrievable; neither overwrites the other |
| AC-25 | Admin adds an action for a nonexistent ticket | Reject the request and create no orphan action record |
| AC-26 | Admin attempts resolution with missing or whitespace-only final action details | Reject resolution; preserve the previous ticket status and action history |
| AC-27 | Saving either the final action or Resolved status fails | Persist neither change; do not report successful resolution |
| AC-28 | Admin creates a reporter-number registration with a valid login token | Persist it in the database and make it available to subsequent WhatsApp authorization checks |
| AC-29 | Admin lists/views or updates a reporter-number registration | Return the saved registration or persist the requested valid changes |
| AC-30 | Caller attempts reporter-number CRUD without a valid login token | Deny access and make no registration changes |
| AC-31 | Admin deletes a reporter user who has tickets | Revoke reporting permission while preserving all existing tickets and their linked actions; ticket retrieval succeeds without the user record |
| AC-32 | Admin changes a reporter's phone number | Preserve user ID and existing ticket associations; cancel any active draft and suppress its timeout notice; require a fresh `/report` from the new number; the old number loses access unless separately registered |
| AC-33 | A registered reporter submits a ticket | Save their department name as a ticket snapshot; no personal-name answer is requested |
| AC-34 | Admin deletes the reporter user or later changes their department name | Existing tickets retain the department-name snapshot captured at submission |
| AC-35 | Admin registers two different WhatsApp numbers under the same department name | Both can report independently; their conversations and ticket user-ID associations remain separate |
| AC-36 | Sender starts `/report` but provides no problem answer for 10 minutes | Draft becomes invalid; no ticket is created |
| AC-37 | Sender supplies a problem but provides no location answer within the next 10 minutes | Draft becomes invalid; no ticket is created |
| AC-38 | Sender issues a new `/report` after expiration | Start a fresh reporting draft; do not carry answers over from the expired draft |
| AC-39 | An authorized reporter's draft expires without a reply | Automatically attempt an expiration notice without waiting for another incoming message; create no ticket |
| AC-40 | Sending an expiration notice fails | Draft remains expired, no ticket is created, and the send failure is available for investigation |
| AC-41 | A timeout job runs after its draft was completed/cancelled or a replacement session began | Do not send a stale expiration notice or alter the newer conversation |
| AC-42 | Reporter cancels a draft containing a wrong answer and sends `/report` | Ask the problem question for a fresh draft; reuse no previous answers and create no ticket from the cancelled draft |
| AC-43 | Admin adds the first non-resolution action to an Open ticket | Save the new linked action and change the ticket to In progress together; no separate status request is needed |
| AC-44 | Saving the first action or its automatic status change fails | Persist neither change; retain the previous ticket/action state |
| AC-45 | Admin adds another ordinary action to an In progress ticket | Append the action, preserve earlier entries, and keep the ticket In progress |
| AC-46 | Admin attempts to reopen a Resolved ticket | Reject the transition and preserve the resolved ticket and its existing history |
| AC-47 | Reporter submits a new complete report about a previously resolved problem | Create a separate Open ticket without reopening or overwriting the previous ticket |
| AC-48 | Admin resolves a ticket successfully | Return/expose the resolved status and final action through the protected API; do not enqueue or send a WhatsApp completion notification |
| AC-49 | Admin resolves an Open ticket with valid new final action details | Save the final action and Resolved status together without requiring a separate progress entry or intermediate In progress state |
| AC-50 | A stale timeout job runs for a draft cancelled by a reporter phone-number change | Send no expiration notice to either the old or new number and do not modify any new reporting conversation |
| AC-51 | Admin edits a saved ordinary action through an authenticated request | Persist the edited details for the selected entry without changing its ticket association or unrelated actions |
| AC-52 | Admin deletes a saved ordinary action through an authenticated request | Remove the selected entry without deleting its ticket, changing its status, or affecting unrelated actions |
| AC-53 | Caller attempts to edit/delete an action without a valid login token | Deny the operation and preserve the action |
| AC-54 | Admin attempts to delete the final resolution entry | Reject deletion; preserve the final entry and Resolved ticket status |
| AC-55 | Admin corrects the final resolution entry with nonempty details | Save the correction while retaining its ticket association, final-resolution role, and Resolved ticket status |
| AC-56 | Admin attempts to replace final resolution details with missing or whitespace-only content | Reject the edit and preserve the previous details and Resolved status |
| AC-57 | Admin deletes every ordinary action from an In progress ticket | Keep the ticket In progress with no remaining ordinary actions; do not revert it to Open |
| AC-58 | Admin attempts to change the original problem or location of a submitted ticket | Reject changes to those fields and preserve the original report; a correction may be recorded through the action-entry API |

Run acceptance checks against the actual chosen integration, not only mocked payloads. Test using separate registered and unregistered sender numbers.

## 14. Delivery milestones

### Milestone 1 — Integration proof

Receive a real message through a test WhatsApp setup, identify its sender/type, check registration, and reply only to registered senders.

Exit evidence: one registered sender receives a reply; an unregistered sender does not.

### Milestone 2 — Complete reporting slice

Implement `/report`, the two questions, persistent drafts, ticket creation, and acknowledgment.

Exit evidence: an actual conversation creates one database ticket with the correct problem and location.

### Milestone 3 — Failure handling and technician operation

Implement input rejection, caption extraction, cancellation, expiration, duplicate handling, delivery failure tracking, and the confirmed login/token-protected API, including reporter-number CRUD, multiple linked actions, and ticket resolution.

Exit evidence: the applicable acceptance criteria pass and the owner can log in, manage reporter-number registrations, retrieve a saved ticket, add multiple action entries, and resolve it through Postman.

### Milestone 4 — Personal demo walkthrough

Use the owner's personal WhatsApp as the reporting client and an integration test number as the proposed bot endpoint. Complete the two-question report, log in through Postman, and retrieve the resulting ticket through the protected API.

Exit evidence: demonstrate one persisted ticket with the correct answers and reference, multiple linked action entries, and Resolved status, plus denied API access without a valid token. A real institutional pilot is future work and is not a release-one completion condition.

No delivery dates are committed in this draft.

## 15. Risks and product tradeoffs

| Risk | Product response |
| --- | --- |
| Staff continue messaging a technician's personal number | Introduce and clearly communicate the support number; measure adoption during pilot |
| Users split one answer into several messages | Explicit one-message prompts; observe before adding more conversation steps |
| A user abandons the second question | Preserve a draft, apply expiry, and distinguish drafts from submitted tickets |
| Images contain important diagnostic details | Explain the current text-only behavior; consider attachments after intake works |
| Duplicate or delayed events corrupt the sequence | Persist state and processing identifiers; design sequential handling and recovery |
| Acknowledgment fails after saving | Preserve the ticket and make outgoing failures visible |
| Phone numbers are reassigned or shared | Maintain registration records and deactivation procedures |
| Integration eligibility or costs are unsuitable | Validate the real setup early, before dashboard work |
| Reports are collected but nobody reviews them | Assign a person and routine for reviewing the technician queue during pilot |

## 16. Future phases

### Phase 2 — Technician dashboard

Potential scope: ticket list/detail, status updates, notes, registration administration, and manual ticket creation. Define user roles and access before implementation.

### Phase 3 — IT support documents and reporting

Owner-requested direction: generate reports, recommendation letters, and other IT support documents from system records. Exact document types, approval authority, templates, and required data remain open.

### Later candidates

An institutional pilot, image attachments, reporter status lookup, proactive notifications, assignments, and broader institutional support may be evaluated after the reporting workflow is reliable. None is a commitment in this PRD. Pilot-related operational guidance elsewhere in this document is preparation for that later stage, not a release-one rollout requirement.

## 17. Decisions for owner review

- [ ] Confirm `/report` as the exact start command.
- [ ] Confirm automatic submission after the location answer, with no third question.
- [x] Repeated `/report` preserves the active draft and its answers, repeats the current question, and does not extend the timeout.
- [ ] Confirm one active draft per sender as the explicit concurrency limit.
- [x] Invalidate conversations after 10 minutes without the expected answer at either question; create no ticket from an incomplete expired conversation.
- [x] Automatically send a notice when a conversation expires; notice failure does not affect expiration.
- [x] `/cancel` immediately cancels an active draft, acknowledges cancellation, and suppresses its timeout notice without creating a ticket.
- [x] Correcting an unfinished report uses `/cancel` and `/report`; exclude `/back` and in-conversation answer editing from release one.
- [ ] Confirm typed building/room locations only for the first version.
- [ ] Confirm image captions count as answers and caption commands are not supported.
- [ ] Confirm Indonesian prompts and the proposed 2,000-character answer limit.
- [x] Release one is a personal demo only.
- [x] Use Node.js with TypeScript for the backend instead of Go.
- [x] The single admin manages database-backed reporter-number registrations through protected Postman CRUD requests and reviews tickets for the personal demo.
- [x] Use stable reporter user IDs on tickets; phone-number changes preserve identity and ticket associations.
- [x] Preserve tickets and action history when a reporter user is deleted.
- [x] Identify reporters by department name, not personal name; preserve the department-name snapshot on historical tickets after deletion.
- [x] Allow multiple registered WhatsApp numbers per department, with distinct reporter identities and conversations.
- [x] Changing a reporter's phone number cancels their unfinished draft and pending timeout notice; the new number starts fresh while submitted tickets remain linked to the same user ID.
- [x] Include a login-token-protected API operated through Postman for listing/viewing tickets; no release-one frontend.
- [x] Use one pre-created admin account; exclude public account registration and multiple-admin support from release one.
- [ ] Decide admin credential format, initial-account setup, and login/token details.
- [x] Support ticket resolution and multiple action entries in a separate table linked to each ticket.
- [x] Require a new nonempty final action description when resolving, saved together with the Resolved status.
- [x] The first non-resolution action automatically moves an Open ticket to In progress; save the action and status together.
- [x] Do not reopen Resolved tickets in release one; returning problems require new reports and retain old ticket history.
- [x] Send no WhatsApp completion notification on resolution; show status and action details through the protected Postman API.
- [x] Allow Open-to-Resolved directly with a required new final action; no separate progress entry is needed.
- [x] Allow the authenticated admin to edit and delete saved action entries through the protected API.
- [x] Protect the final resolution action from deletion; permit corrections only with nonempty details and preserve Resolved status.
- [x] Deleting ordinary actions never changes ticket status; an In progress ticket stays In progress even if all ordinary actions are deleted.
- [x] Keep submitted problem/location fields read-only; record corrections in action entries.
- [ ] Confirm action actor/time metadata.
- [ ] Set the integration/hosting budget and choose the support-number setup.
- [ ] Set retention, backup, pilot duration, and success targets before real use.

## 18. Revision log

| Version | Date | Change |
| --- | --- | --- |
| 0.1 | 3 November 2026 | Initial editable draft based on the owner's WhatsApp reporting requirements; proposed defaults and unresolved decisions explicitly labeled |
| 0.2 | 11 November 2026 | Confirmed personal-demo scope, Node.js/TypeScript backend, and login-token-protected Postman API; deferred institutional pilot and kept status updates proposed |
| 0.3 | 11 November 2026 | Confirmed one pre-created admin account; excluded public account registration and multiple-admin support from release one |
| 0.4 | 11 November 2026 | Confirmed ticket resolution and multiple linked action entries per ticket; final-action and transition rules remain open |
| 0.5 | 11 November 2026 | Confirmed a new final action is mandatory on resolution; added acceptance criteria for validation and all-or-nothing persistence |
| 0.6 | 11 November 2026 | Confirmed protected database-backed reporter-number CRUD through Postman; deletion/history semantics remain open |
| 0.7 | 11 November 2026 | Confirmed stable reporter user IDs, editable phone numbers, and ticket/action preservation after user deletion; historical reporter display remains open |
| 0.8 | 11 November 2026 | Confirmed department names instead of personal names and persistent department-name snapshots on tickets |
| 0.9 | 11 November 2026 | Confirmed multiple reporter numbers per department with separate user IDs and reporting conversations |
| 0.10 | 11 November 2026 | Confirmed 10-minute unanswered-question expiration and no ticket from expired incomplete conversations; expiration-notice behavior remains open |
| 0.11 | 11 November 2026 | Confirmed automatic expiration notices; added delivery-failure and stale-timeout handling requirements |
| 0.12 | 11 November 2026 | Confirmed immediate cancellation through `/cancel`, cancellation acknowledgment, and suppression of the cancelled draft's timeout notice |
| 0.13 | 11 November 2026 | Confirmed cancel-and-restart for answer corrections; excluded `/back` and previous-answer editing from release one |
| 0.14 | 11 November 2026 | Confirmed automatic Open-to-In progress transition on the first non-resolution action, with all-or-nothing persistence |
| 0.15 | 11 November 2026 | Confirmed no reopening of resolved tickets; returning problems create new tickets while preserving historical records |
| 0.16 | 11 November 2026 | Confirmed no WhatsApp completion notification; resolution remains visible through the protected Postman API |
| 0.17 | 11 November 2026 | Confirmed direct Open-to-Resolved with a required new final action and no preliminary progress entry |
| 0.18 | 11 November 2026 | Confirmed repeated `/report` preserves the current draft and deadline while repeating the current question |
| 0.19 | 11 November 2026 | Confirmed cancellation of active drafts and pending timeout notices on reporter phone-number changes; existing ticket associations remain intact |
| 0.20 | 11 November 2026 | Confirmed admin action-entry editing/deletion; final-resolution safeguards and deletion status effects remain open |
| 0.21 | 11 November 2026 | Confirmed final resolution entries cannot be deleted and may only be corrected with nonempty details while retaining Resolved status |
| 0.22 | 11 November 2026 | Confirmed ordinary action deletion preserves ticket status, including when all progress entries are removed |
| 0.23 | 11 November 2026 | Confirmed submitted problem/location fields are read-only for admin and reporters; corrections use action entries |
