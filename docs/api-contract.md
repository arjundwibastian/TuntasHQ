# TuntasHQ API

The clean rebuild uses the Go starter's envelopes. Read and update responses return `200` with `{"data": {...}}`. Creation returns `201` with the same envelope. Lists return `{"data":[],"meta":{"page":1,"limit":20,"has_more":false}}`. The portal list includes `total` and `departments` within `meta`. Logout and successful deletion return an empty `204`. Errors have `{"error":{"code":"invalid_input","message":"Invalid request"}}`. Meta's verification challenge and event acknowledgment use the provider's plain-text protocol.

| Status | Common causes |
| --- | --- |
| 400 | Malformed JSON, unsupported fields, invalid ID syntax, status, pagination, or field values |
| 401 | Invalid credentials, missing credentials, expired or revoked session |
| 403 | Invalid portal Origin/header or failed webhook verification |
| 404 | Missing resource or route |
| 405 | Unsupported method |
| 409 | Duplicate reporter or conflicting ticket/action state |
| 429 | Login attempt limit |
| 503 | Temporarily unavailable dependency or disabled Meta integration |
| 500 | Unexpected application error |

List defaults are `page=1` and `limit=20`. Use integer page numbers beginning at 1 and a limit of 1–100. Ordering is newest first with an ID tie-breaker. Timestamps are UTC RFC 3339. JSON mutation bodies accept only their stated keys.

## Admin

`POST /api/auth/login` accepts `username` and `password`. Its data object contains `token` and `expires_at`. The token lasts one hour. Send `Authorization: Bearer <token>` on each administrative request.

| Method and path | Body or filters | Data |
| --- | --- | --- |
| `GET /api/reporters` | `page`, `limit` | Reporter array |
| `POST /api/auth/logout` | | Empty 204 and revoked bearer token |
| `POST /api/reporters` | `department_name`, `username`, `password`, optional `phone`, optional `active` | Reporter |
| `GET /api/reporters/{id}` | | Reporter |
| `PATCH /api/reporters/{id}` | One or more of the reporter creation fields | Reporter |
| `DELETE /api/reporters/{id}` | | Empty 204 |
| `GET /api/tickets` | `page`, `limit`, optional `status`, `q`, `department` | Administrative ticket array |
| `GET /api/tickets/{id}` | | Administrative ticket with chronological `actions` |
| `PATCH /api/tickets/{id}` | One or both of `problem`, `location` | Updated administrative ticket |
| `DELETE /api/tickets/{id}` | | Empty 204. Removes the ticket from both history views and retains related records |
| `POST /api/tickets/{id}/actions` | `details` | Created ordinary action |
| `PATCH /api/tickets/{id}/actions/{actionId}` | `details` | Updated action |
| `DELETE /api/tickets/{id}/actions/{actionId}` | | Empty 204 for an ordinary action |
| `POST /api/tickets/{id}/resolve` | `details` | Created final action |

A reporter response has `id`, `department_name`, `phone`, `username`, `active`, `created_at`, and `updated_at`. A web-only account has `phone: ""`. Set `phone` to an empty string when updating a provisioned account to remove WhatsApp access. A legacy unprovisioned row has `username: null`. An administrative ticket includes the portal ticket fields and `reporter_id`, which becomes null if the reporter account is deleted. An action includes `id`, `ticket_id`, `kind`, `details`, `created_by`, `created_at`, `updated_by`, and `updated_at`. The edit fields remain null until edited.

## Reporter portal

| Method and path | Body or filters | Data |
| --- | --- | --- |
| `POST /api/portal/auth/login` | `username`, `password` | `id`, `username`, `department_name` and session cookie in a header |
| `GET /api/portal/auth/me` | | Current account |
| `POST /api/portal/auth/logout` | | Empty 204 and cleared cookie |
| `GET /api/portal/tickets` | `q`, `department`, `status`, `page`, `limit` | Safe ticket array |
| `POST /api/portal/tickets` | `problem`, `location` | Open web ticket with its reference, plus a `Location` header |
| `GET /api/portal/tickets/{id}` | | Safe ticket detail |

Cookie mutations require the exact `PORTAL_ORIGIN` and `X-TuntasHQ-Request: 1`. The one-hour `tuntashq_reporter` cookie is HttpOnly, SameSite Strict, scoped to `/api/portal`, and Secure with `NODE_ENV=production`. The app sends same-origin credentials. Admin bearer tokens and reporter cookies have separate lookups. The login limit is five attempts per minute per client IP for each login route.

Web submission takes the department from the reporter's account and trims both fields. Each field accepts 1–2,000 characters. An optional UUID `Idempotency-Key` identifies a logical submission per reporter. The first successful submission returns 201, and a repeat with the same key returns the existing ticket with 200, or 404 if it has since been deleted.

The safe ticket data has `id`, `reference`, `department_name`, `problem`, `location`, `status`, `source`, `created_at`, `updated_at`, and `resolved_at`. Sources are `web` and `whatsapp`. Statuses are `open`, `in_progress`, and `resolved`. Unresolved tickets have a null resolution timestamp. Reference/problem search is case-insensitive and literal, including `%` and `_`. Department and status filters combine with search. Any provisioned active reporter can see all departments' visible submitted tickets.

## Provider and health

- `GET /healthz` pings PostgreSQL and returns `{"data":{"status":"ok"}}` when healthy.
- `GET /webhooks/whatsapp` verifies `hub.mode` and `hub.verify_token`, then returns the challenge.
- `POST /webhooks/whatsapp` verifies `X-Hub-Signature-256` against the raw body, accepts events for the configured Meta sender ID, and records deliveries separately from incoming messages. A successful response is plain-text `EVENT_RECEIVED`. Use the supplied test number and an HTTPS callback.
