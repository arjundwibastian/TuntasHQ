# Reporter portal

Active reporters with credentials can create reports through **Buat laporan** and read submitted tickets from all departments. Reporters with a registered number can also use `/report` in WhatsApp when the bot is configured. Only admins can edit, progress, resolve, or delete existing tickets.

## Accounts

New reporter records require a department name, username, and password. Supply an international phone number to enable WhatsApp reporting. The active flag defaults to true. Log in as admin and use **Create reporter**. For an existing record whose username is null, use **Provision existing reporter credentials** with both a username and a password. Distribute credentials individually through your administrative process.

Usernames are trimmed and normalized to lowercase. They contain 3–64 ASCII characters, start with a letter or digit, and then allow letters, digits, dots, underscores, and hyphens. Passwords contain 12–1,024 UTF-16 code units and may contain spaces. A NUL is invalid. Both admin and reporter passwords use salted scrypt. A normalized username is unique, and different reporters can share the same department label.

Changing a username or password revokes existing portal sessions. Deactivation revokes sessions and cancels the active WhatsApp draft. Changing the phone number changes the reporting binding, while password-only changes leave the draft active. Deletion removes credentials and sessions and retains ticket snapshots and actions. Reactivation requires a new login.

## Browser behavior

Login sets an HttpOnly, SameSite Strict one-hour cookie scoped to `/api/portal`. In production it is Secure. Login, logout, and web submission compare the exact configured Origin and require `X-TuntasHQ-Request: 1`. The portal probes its session on startup, when revisited, and while visible. Expiry or revocation clears protected browser state. Logout revokes the session on the server before clearing the browser session.

The list shows 12 results per page with combined search, department, and status filters. It searches references and problems literally and case-insensitively. Department options are historical labels from the full dataset. Result rows contain safe ticket fields. Times display in Indonesian and Asia/Jakarta with WIB. See [the API contract](api-contract.md) for exact envelopes, [setup](../README.md) for local and production routing, and [verification](verification.md) for test execution.
