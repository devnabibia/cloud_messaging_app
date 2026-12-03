# Cloud Messaging App

A Firebase-free, self-hosted real-time messaging application built with Go, PostgreSQL, and WebSockets.

## Features

- User registration and login with salted PBKDF2-HMAC-SHA256 password hashes.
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

The application creates its isolated `cloud_messaging` schema and required tables on startup. Open http://localhost:8080.

To test messaging, register two different accounts using separate browsers or an incognito window, then create a conversation and exchange messages.

## Deploy on Render

The deployed service is configured to use the `feature/firebase-free-chat` branch and the Dockerfile in the repository.

Required environment variables:

- `DATABASE_URL`: PostgreSQL connection string. Use a managed PostgreSQL instance and keep this value private.
- `JWT_SECRET`: a randomly generated secret of at least 32 characters.

The server listens on Render's `PORT` and exposes `/health`. The health endpoint checks the PostgreSQL connection and returns HTTP 503 if the database is unavailable.

The app uses the dedicated PostgreSQL schema `cloud_messaging`; it does not create or modify the default schema used by other applications.

## API

All endpoints except `/health` and registration/login require `Authorization: Bearer <token>`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/health` | Database-backed health check |
| POST | `/api/auth/register` | Create account |
| POST | `/api/auth/login` | Sign in |
| GET | `/api/me` | Current account |
| GET | `/api/users` | List available contacts |
| GET/POST | `/api/conversations` | List or create conversations |
| GET/POST | `/api/conversations/{id}/messages` | Read or send messages |
| GET | `/ws?conversationId={id}&token={token}` | Real-time conversation stream |

Registration body:

```json
{"name":"Alex","email":"alex@example.com","password":"at-least-10-characters"}
```

Create a conversation (include the other user's ID):

```json
{"title":"Project team","participantIds":["other-user-id"]}
```

Send a message:

```json
{"body":"Hello there"}
```

## Launch status

Implemented baseline protections include authenticated API access, conversation membership checks, salted password hashing, per-IP API rate limits, browser security headers, and serialized WebSocket writes. The repository includes automated tests for the rate limiter and security headers.

The following items still need to be completed before treating this as a production service for the general public:

- Configure a transactional email provider and implement verified-email onboarding and password reset. These are not active because no email provider credentials or sending domain are configured.
- Add account deletion and abuse reporting/moderation workflows.
- Publish a privacy policy and terms of service with a real support contact.
- Configure automated database backups and test a restore.
- Move the database off the temporary free Render plan. The current Render PostgreSQL instance is on the free plan and is scheduled to expire on **1 January 2027**. The app will lose database availability if that database expires or is deleted. A paid database or a migration to another durable PostgreSQL provider is required.
- Upgrade the web service from Render's free plan if consistent availability and faster wake-up are required. The free service can spin down after inactivity.
- Add monitoring/alerting and run end-to-end tests with multiple real accounts before broad public promotion.

The app is currently suitable for a limited public beta while these launch blockers are addressed. Do not promise offline push notifications: WebSockets deliver messages while users are online; offline notifications require a separate push provider.

## Security notes

- Passwords are stored as salted password hashes, not plaintext.
- API access is authenticated and conversation reads/writes are checked against participant membership.
- Use HTTPS in production; the browser should use secure WebSockets when served over HTTPS.
- Never commit database connection strings or JWT secrets.
- This app is a single-instance MVP. Do not scale to multiple application instances until WebSocket fan-out and deployment behavior are coordinated across instances.

