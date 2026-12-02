# Cloud Messaging App

A Firebase Cloud Messaging control centre built with Go. The original FCM Go client library remains available in the repository root; this project adds a REST API and responsive web dashboard.

## Features

- Firebase Admin SDK using Application Default Credentials or service-account JSON.
- Register device tokens and update platform/user metadata.
- Send notifications to one device, all registered devices, or an FCM topic.
- Multicast requests in batches of up to 500 tokens.
- Subscribe and unsubscribe tokens to topics.
- Admin-protected device listing, sending, topic management, and notification history.
- Health/status endpoints, Docker support, and a Render Blueprint.
- JSON-file storage for a small single-instance deployment.

## Run locally

Requirements: Go 1.22+ and a Firebase project with Cloud Messaging enabled.

1. Create a Firebase service account in Firebase Console → Project settings → Service accounts.
2. Set credentials using either `FIREBASE_CREDENTIALS_JSON` (the complete JSON string) or `GOOGLE_APPLICATION_CREDENTIALS` (path to a local JSON file).
3. Set an admin key and start the API:

```bash
export ADMIN_API_KEY="replace-with-a-long-random-secret"
export GOOGLE_APPLICATION_CREDENTIALS="$PWD/service-account.json"
go run ./cmd/server
```

Open http://localhost:8080. Never commit a service-account JSON file or real API key.

## API

Admin endpoints require `Authorization: Bearer <ADMIN_API_KEY>`. Requests and responses use JSON.

| Method | Path | Auth | Purpose |
|---|---|---|---|
| GET | `/health` | No | Liveness check |
| GET | `/api/status` | No | Service and record counts |
| POST | `/api/devices` | No | Register/update a device token |
| GET | `/api/devices` | Yes | List registered devices |
| POST | `/api/send` | Yes | Send a notification |
| GET | `/api/history` | Yes | Read notification history |
| POST | `/api/topics/subscribe` | Yes | Subscribe tokens to a topic |
| POST | `/api/topics/unsubscribe` | Yes | Unsubscribe tokens from a topic |

Send to all registered devices:

```bash
curl -X POST http://localhost:8080/api/send \
  -H "Authorization: Bearer $ADMIN_API_KEY" -H "Content-Type: application/json" \
  -d '{"title":"Hello","body":"A message from Cloud Messaging"}'
```

For one device, include `"token":"FCM_DEVICE_TOKEN"`. For a topic, include `"topic":"news"`. Optional custom data is a string map in `"data"`.

Register a token:

```bash
curl -X POST http://localhost:8080/api/devices -H "Content-Type: application/json" \
  -d '{"token":"FCM_DEVICE_TOKEN","platform":"web","userId":"user-123"}'
```

Topic management body: `{"topic":"news","tokens":["FCM_TOKEN_1"]}`.

## Deploy on Render

The included `render.yaml` is configured for Render's free web-service plan, so the first deployment can be tested without provisioning a paid persistent disk.

1. Create/approve the Blueprint from this repository and the `feature/messaging-platform` branch (or merge the branch and point Render at `main`).
2. In the Render service environment, set `FIREBASE_CREDENTIALS_JSON` to the complete service-account JSON contents. Never put this value in Git.
3. Render generates `ADMIN_API_KEY`; copy it from the service environment and enter it in the dashboard.
4. Open the generated Render URL and check `/health`.

**Free-plan storage is ephemeral.** Device registrations and notification history can be lost when the service restarts or redeploys. For persistent production storage, upgrade the service and attach a persistent disk mounted at `/app/data`, then set `DATA_FILE=/app/data/messaging.json`.

The Firebase service account must be permitted to send Firebase Cloud Messaging messages in the target project.

## Production notes

- Device registration is a client-facing endpoint. Add app-level attestation or another registration policy before exposing it to untrusted clients at scale.
- The status endpoint checks server readiness; it does not send a test notification.
- FCM success counts mean accepted by FCM, not proof that a device displayed the notification.
- The JSON store is intended for a small single-instance deployment. Use PostgreSQL for multi-instance production workloads.
- The original reusable Go package remains in the repository root under package `fcm`.
