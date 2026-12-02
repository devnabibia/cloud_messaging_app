# Cloud Messaging App

A Firebase-free, self-hosted real-time messaging application built with Go. It includes user registration and login, private/group conversations, message history, and live updates over WebSockets.

## Features

- User registration and login with salted PBKDF2-HMAC-SHA256 password hashes.
- Signed bearer tokens with seven-day expiry; no third-party identity provider.
- Private and group conversations with participant membership checks.
- Persistent message history and real-time WebSocket message delivery.
- Responsive browser interface for account creation, contacts, conversations, and chat.
- Health endpoint, Docker image, and Render Blueprint.
- No Firebase project, service account, or external push provider required.

## Run locally

Requirements: Go 1.22+.

```bash
cp .env.example .env
# Set JWT_SECRET to a random value of at least 32 characters.
export JWT_SECRET="$(openssl rand -hex 32)"
export DATA_FILE="./data/messaging.json"
go run ./cmd/server
```

Open http://localhost:8080, create an account, then register another account in a second browser/incognito window to test messaging.

## API

All endpoints except `/health` and registration/login require `Authorization: Bearer <token>`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/health` | Health check |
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

Create a group or direct conversation (include the other user's ID):

```json
{"title":"Project team","participantIds":["other-user-id"]}
```

Send a message:

```json
{"body":"Hello there"}
```

## Deploy on Render

The included `render.yaml` defines a free Docker web service and generates `JWT_SECRET` automatically.

1. Approve the Blueprint for this repository and the `feature/firebase-free-chat` branch.
2. Wait for the Docker build and deployment to finish.
3. Open the generated Render URL and create an account.
4. Test with a second account in another browser.

No Firebase configuration or third-party messaging account is needed.

**Storage note:** the free Render filesystem is ephemeral. Accounts, conversations, and messages may be lost when the service restarts or redeploys. For persistent production use, connect a managed PostgreSQL database or use a paid persistent disk and configure `DATA_FILE` on that disk. This initial implementation is a single-instance JSON-backed MVP; do not run multiple replicas against the same JSON file.

## Security and operational notes

- Passwords are never stored in plaintext.
- API access is scoped to authenticated users; only conversation participants can read or post messages.
- WebSocket subscriptions are authenticated and checked against conversation membership.
- Use HTTPS in production; the browser automatically selects secure WebSockets on HTTPS pages.
- Configure rate limiting, email verification, password reset, abuse reporting, and durable database backups before broad public launch.
- WebSockets provide in-app real-time delivery while users are online. Native mobile/browser push notifications while offline require a separate push provider and are not part of this Firebase-free build.

The original Go FCM client library files remain in the repository root for compatibility, but the deployed chat server does not initialize or call Firebase.
