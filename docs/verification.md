# Release-one verification

## Implementation checklist

- [x] 1. Webhook challenge, signature, payload adapter and text sender; live integration gate explicitly pending.
- [x] 2. Single-admin setup/login and protected reporter CRUD.
- [x] 3. Persistent problem/location conversations and atomic ticket acknowledgment intent.
- [x] 4. Database deadlines, duplicate protection, cancellation, arbitration and recoverable outgoing work.
- [x] 5. Ticket actions, protected final actions, resolution, migrations, Postman and documentation.
- [ ] Live WhatsApp acceptance gates below. Code completion does not close these gates.

The original documents and archived PRD are preserved. No existing implementation was present. See the final execution record below for commands actually attempted and their results.

## Live gate and safe tunnel

The owner's account exists and Meta's outbound test message already reached their personal WhatsApp (owner-reported). Incoming webhook delivery is **not verified**. No personal account conversion, registration as an API sender, migration, or deregistration is part of these steps.

1. In Meta's API setup, retain the **test number** as sender. Keep your personal phone only in Meta's test-recipient list. Copy the test sender's phone-number ID, app secret, access token and supported Graph version into local `.env`.
2. Choose a long random `META_VERIFY_TOKEN`, start PostgreSQL, apply migrations, create the admin, and start the backend. Keep the database bound to localhost.
3. For an installed Cloudflare Tunnel client, create a local ingress file under `.test-data/tunnel.yml`. Substitute your existing tunnel UUID and credentials-file path; do not commit that credentials file. Configure a hostname routed to this tunnel. The path expression excludes the admin API:

   ```yaml
   tunnel: YOUR_TUNNEL_UUID
   credentials-file: C:/path/to/YOUR_TUNNEL_UUID.json
   ingress:
     - hostname: YOUR_WEBHOOK_HOSTNAME
       path: ^/webhooks/whatsapp/?$
       service: http://127.0.0.1:3000
     - service: http_status:404
   ```

   ```powershell
   cloudflared tunnel --config .test-data/tunnel.yml run
   ```

   A public tunnel was not created by this implementation session. Use a tunnel you control; the admin API does not need public exposure. The backend remains authenticated even if a broader tunnel is deliberately used.

4. Set Meta's callback URL to `https://YOUR_WEBHOOK_HOSTNAME/webhooks/whatsapp` with the same verification token; subscribe the app/WABA to `messages`. The GET challenge should be echoed exactly. Test a signed POST through actual inbound delivery, not just the subscription handshake or Meta's synthetic dashboard test.
5. With the personal phone Meta-allowed but absent/inactive in the app DB, send `/report`. Confirm `incoming_processed` outcome `unauthorized`, no outgoing job, no session and no ticket.
6. Login in Postman and register/activate the same phone. Send `/report`, a problem, and a location. Confirm the phone receives both questions and the acknowledgment. Retrieve the resulting ticket in Postman and compare the reference, immutable original answers and department snapshot.
7. Capture operational evidence: provider message ID, `messages[].timestamp` and its UTC conversion, `received_at`, `admitted_at`, type, resulting session ID and ticket reference. Logs contain IDs, timestamps, content kind and outcome, never raw report text, token or app secret. To compare the original payload fields, inspect Meta's delivery tools locally; do not commit private payloads. Confirm that the timestamp represents the provider's user-message time, distinct from delivery callbacks. If that assumption fails, stop acceptance and revise the adapter mapping.
8. Use an image caption for an answer. Send image-only, audio and a reaction to confirm handling; no media should be downloaded. Explicitly observe a two-message problem turning the second message into location (known demo limitation).
9. Leave a real draft idle for **10 minutes** and record terminal expiry plus the actual phone notice. Repeat with a new unsupported message or repeated `/report` before expiry and confirm the deadline is based on that new message. Automated shortened/controlled clocks do not prove this live delay.
10. Test `/cancel`, replacement drafts, missing/expired admin tokens, reporter number change/deactivation, duplicate event IDs, both resolution paths, a repeated resolution conflict and retention after reporter deletion. API completion must send no WhatsApp resolution notification.

If the personal phone becomes requested as the API sender, stop that onboarding path and return to the test-number setup. No second SIM is required.

## Acceptance mapping

| PRD checks | Automated coverage / live dependency                                                                                                         |
| ---------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| A01–A02    | HMAC/challenge and authorization fixtures; actual phone exchange pending                                                                     |
| A03–A05    | Admin hash/expiry/setup, API protection, normalization, duplicate reporter and isolation integration tests                                   |
| A06–A11    | Stateful conversation, caption command priority, invalid/unsupported/reaction, dedupe, older events, cancellation/replacement tests          |
| A12–A18    | Exact boundary, refresh/revision, concurrent expiry, delayed admission, restart and outgoing failure tests; real ten-minute run pending      |
| A19–A23    | Database failure injection and rollback, failed acknowledgment, binding revocation and retained snapshot tests                               |
| A24–A34    | Both lifecycle paths, concurrent resolution, status rollback, protected final identity, strict action inputs and absent edit-original routes |
| A35        | Status adapter and delivery fields; real provider delivery callback pending                                                                  |
| A36        | Export/restore procedure below; actual verification must be recorded separately                                                              |
| A37        | Known split-message behavior implemented; observe on the real phone                                                                          |

The integration suite requires actual PostgreSQL. No in-memory database or mock establishes locking correctness. Synthetic two-phone events prove backend isolation only. Test databases must end in `_test`, and each test owns a unique schema.

## Export and restore

Use the PostgreSQL tools matching your installed server, or run inside the Compose container. Keep the export local and ignored:

```powershell
docker compose exec postgres pg_dump -U tuntashq -d tuntashq -Fc -f /tmp/tuntashq.dump
docker compose cp postgres:/tmp/tuntashq.dump .test-data/tuntashq.dump
docker compose exec postgres createdb -U tuntashq tuntashq_restore_test
docker compose exec postgres pg_restore -U tuntashq -d tuntashq_restore_test /tmp/tuntashq.dump
docker compose exec postgres psql -U tuntashq -d tuntashq_restore_test -c "SELECT reference,department_name,status FROM tickets ORDER BY reference;"
docker compose exec postgres psql -U tuntashq -d tuntashq_restore_test -c "SELECT ticket_id,kind,details FROM ticket_actions ORDER BY created_at,id;"
```

Create `.test-data` before copying if necessary. Never restore over the application database as a test. Compare reporter IDs/bindings, session deadlines, ticket references/answers/snapshots, actions and outgoing states with the source. Start a separate backend against the restore only when appropriate, and keep real provider credentials out of restoration tests to avoid duplicate sends. Record counts and selected IDs; keep private content out of committed evidence.

## Execution record

Local execution on 11 November 2026, using Node 24.16.0 and PostgreSQL 18.4:

| Check                                                                          | Observed result                                                                                                                                                                                                                |
| ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Runtime/tooling install                                                        | Completed from local npm caches after registry DNS failed; lockfile included                                                                                                                                                   |
| Formatting, ESLint with type-aware rules, strict type checking, compiled build | Passed                                                                                                                                                                                                                         |
| `npm test`                                                                     | 15 passed; includes synthetic webhook challenge/signature, payload and clock validation, password hashing, input limits, log redaction, Meta failure classification and independent expiry polling during a slow outgoing call |
| Migration and `tests/sql/invariants.sql` on PostgreSQL 18.4 standalone backend | Passed: active-session uniqueness, single submission, protected final identity/details, retained ticket/actions after physical reporter deletion                                                                               |
| `npm run test:integration`                                                     | Attempted; setup failed with `connect EACCES 127.0.0.1:55439` before any of the initial 21 cases exercised the application. The completed suite contains 26 PostgreSQL/API cases. These have **not passed** in this session.   |
| Docker daemon                                                                  | Access denied to Docker Desktop's named pipe in this session                                                                                                                                                                   |
| Database export/restore                                                        | Procedure supplied; actual export/restore not verified                                                                                                                                                                         |
| Real WhatsApp                                                                  | No Meta credentials or public callback configured; no real incoming exchange, caption/timestamp confirmation, or ten-minute delivery verified                                                                                  |

Standalone SQL checks validate database constraints, not multi-connection locking or the HTTP/application flow. Run `npm run check` from a session that permits local PostgreSQL connections before accepting the concurrency/rollback/restart behavior. A GitHub Actions workflow supplies PostgreSQL 17 for the same full check when this code is placed in a repository; that workflow has not been run here.

After those local checks, complete the real gate above using Meta's test sender and your unchanged personal account. Record actual phone outcomes separately from simulated events. No real credentials, tokens, private payloads or account changes were made by this implementation.
