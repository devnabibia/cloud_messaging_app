# Cloud Messaging App

A Firebase-free real-time messaging application built with Go, PostgreSQL, and WebSockets.

## Features

- Account registration and login with salted PBKDF2-HMAC-SHA256 password hashes.
- Resend email verification and password reset with expiring, single-use tokens.
- Signed bearer tokens with seven-day expiry.
- Private and group conversations with participant membership checks.
- Persistent user, conversation, and message data in PostgreSQL.
- Real-time in-app message delivery over WebSockets.
- Responsive browser interface.
- Health endpoint, Docker image, and Render deployment configuration.
- No Firebase project or service account required.

## Run locally

Requirements: Go 1.22+ and PostgreSQL.

1. Create a PostgreSQL database.
2. Set the environment variables:

```bash
export DATABASE_URL="postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=require"
export JWT_SECRET="$(openssl rand -hex 32)"
export PORT=8080
```

3. Start the server:

```bash
go run ./cmd/server
```

The application creates its isolated cloud_messaging schema and required tables on startup. Open http://localhost:8080.

To test messaging, register two different accounts using separate browsers or an incognito window, then create a conversation and exchange messages.

## Deploy on Render

The deployed service is configured to use the feature/firebase-free-chat branch and the Dockerfile in the repository.

Required environment variables:

- DATABASE_URL: PostgreSQL connection string. Keep this value private.
- JWT_SECRET: randomly generated secret of at least 32 characters.

The server listens on Render's PORT and exposes /health. The health endpoint checks the PostgreSQL connection and returns HTTP 503 if the database is unavailable.

The app uses the dedicated cloud_messaging PostgreSQL schema; it does not create or modify the default schema used by other applications.

## API

All endpoints except /health and registration/login require Authorization: Bearer <token>.

| Method | Path | Purpose |
|---|---|---|
| GET | /health | Database-backed health check |
| POST | /api/auth/register | Create account |
| POST | /api/auth/login | Sign in (verified email required for new accounts) |
| POST | /api/auth/verification/resend | Resend verification email |
| POST | /api/auth/verification/confirm | Verify email using one-time token |
| POST | /api/auth/password/forgot | Request password reset email |
| POST | /api/auth/password/reset | Set a new password using one-time token |
| GET | /api/me | Current account |
| GET | /api/users | List available contacts |
| GET/POST | /api/conversations | List or create conversations |
| GET/POST | /api/conversations/{id}/messages | Read or send messages |
| GET | /ws?conversationId={id}&token={token} | Real-time conversation stream |

## Support and public notices

- Support, privacy requests, account deletion requests, and abuse reports: **nangendodennis@gmail.com**
- [Privacy notice draft](web/privacy.html)
- [Terms of use draft](web/terms.html)
- [Transactional email setup](docs/EMAIL_SETUP.md)
- [Operations and backups](docs/OPERATIONS.md)
- [Admin support-request review](docs/ADMIN_SUPPORT.md)

The privacy notice and terms are drafts and need review before being treated as final legal documents. The app accepts authenticated in-app support, abuse, privacy, and account-deletion requests and stores them in the isolated cloud_messaging schema. These are requests for manual handling, not automatic account deletion or a full moderation console. Support follow-up is handled through nangendodennis@gmail.com.

## Free-tier operations

- The Render web service remains on the free plan and may spin down after inactivity.
- The current PostgreSQL database is on the free plan and is scheduled to expire on **1 January 2027**. The app will lose database availability if that database expires or is deleted. Keep this as a temporary beta setup and plan a migration before that date.
- A weekly GitHub Actions workflow exports only the cloud_messaging schema and encrypts it before upload. It requires repository Actions secrets DATABASE_URL and BACKUP_ENCRYPTION_PASSPHRASE. Artifacts are retained for 30 days; this is not a permanent backup service.
- A scheduled GitHub Actions health check requests the deployed /health endpoint every 30 minutes. Failures are visible in the Actions tab; configure GitHub notification preferences to receive workflow failure emails.
- Resend sends verification and password-reset emails. Configure `RESEND_API_KEY`, `EMAIL_FROM`, and `APP_BASE_URL` in Render. See docs/EMAIL_SETUP.md.

## Launch status and security

Implemented baseline protections include authenticated API access, conversation membership checks, salted password hashing, per-IP API rate limits, browser security headers, and serialized WebSocket writes. Automated tests cover the rate limiter and security headers.

Still outstanding before a full public launch:

- Complete end-to-end verification and password-reset delivery tests after deployment.
- Configure the admin-only support-request review page with `ADMIN_USER_ID`; account deletion requests still require manual handling and moderation remains basic.
- Review and finalize privacy and terms documents.
- Configure the encrypted backup secrets and perform a test restore.
- Migrate the database to durable storage before the free database expires.
- Run multi-account end-to-end tests and establish operational incident procedures.

Do not promise offline push notifications: WebSockets deliver messages while users are online; offline notifications require a separate push provider.

Security notes:
- Passwords are stored as salted hashes, not plaintext.
- Conversation reads and writes are checked against participant membership.
- Use HTTPS in production; the browser uses secure WebSockets when served over HTTPS.
- Never commit database connection strings, JWT secrets, or email API keys.
- This is a single-instance MVP. Do not scale horizontally until WebSocket fan-out is coordinated across instances.
