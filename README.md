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

## Production readiness

Before inviting the public, complete and verify:

- End-to-end tests for registration, login, direct and group conversations, message history, and WebSocket reconnects.
- Rate limiting and abuse controls for authentication and messaging endpoints.
- Email verification, password reset, account deletion, and user reporting/moderation.
- Automated PostgreSQL backups and a tested restore procedure.
- Monitoring and alerting for application errors, database health, and service availability.
- Privacy policy and terms of service.
- A custom domain and clear support/contact details.

Render's free web-service plan may spin down after inactivity, so the first request after an idle period can be slow. Upgrade the service plan for consistently available production service. WebSockets provide live in-app delivery while users are connected; offline push notifications require a separate push-notification service and are not included.

## Security notes

- Passwords are stored as salted password hashes, not plaintext.
- API access is authenticated and conversation reads/writes are checked against participant membership.
- Use HTTPS in production; the browser should use secure WebSockets when served over HTTPS.
- Never commit database connection strings or JWT secrets.
- This app is a single-instance MVP. Do not scale to multiple application instances until WebSocket fan-out and deployment behavior are coordinated across instances.

