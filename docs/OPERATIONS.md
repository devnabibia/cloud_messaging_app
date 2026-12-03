# Cloud Messaging Operations

## Support contact

Support, privacy requests, abuse reports, and account deletion requests: **nangendodennis@gmail.com**.

## Current hosting limitations

- Render web service is on the free plan and may spin down after inactivity.
- The current PostgreSQL instance is on the free plan and is scheduled to expire on **1 January 2027**.
- The scheduled GitHub Actions workflow exports only the cloud_messaging schema. It requires the repository secrets DATABASE_URL and BACKUP_ENCRYPTION_PASSPHRASE.
- This repository is public. Backups are encrypted before upload; never upload an unencrypted database dump or put the encryption passphrase in the repository.
- Workflow artifacts are retained for 30 days. This is a temporary recovery aid, not a substitute for durable off-site backups.
- The app is a single-instance deployment. Do not scale horizontally until WebSocket fan-out is coordinated.

## Configure the free backup workflow

1. In the GitHub repository, open **Settings → Secrets and variables → Actions**.
2. Add a repository secret named DATABASE_URL containing the PostgreSQL connection string.
3. Generate a strong random passphrase (at least 32 random characters) and add it as BACKUP_ENCRYPTION_PASSPHRASE. Keep a secure offline copy; without it, backups cannot be decrypted.
4. Run **Actions → PostgreSQL schema backup → Run workflow** once and confirm that the run succeeds and contains an encrypted .dump.enc artifact.
5. Check the weekly scheduled runs.
6. Periodically download an artifact, decrypt it using the passphrase, and rehearse restoring it to a separate test database. Never test a restore against production.

The workflow exports only cloud_messaging, not other schemas in the shared PostgreSQL database. The backup is encrypted using OpenSSL AES-256-CBC with PBKDF2 before it is uploaded. Protect the passphrase as carefully as the database password.

## Health monitoring

The scheduled health-check workflow requests /health. GitHub Actions records failures in the Actions tab. Configure GitHub notification preferences for workflow failures if you want email notifications. This is basic monitoring, not an uptime SLA or an on-call alerting system.

## Incident checklist

1. Check Render service events and logs.
2. Check the latest GitHub Actions health-check and backup runs.
3. Confirm the database is reachable before restarting or changing configuration.
4. Do not print or paste DATABASE_URL, JWT_SECRET, or email API keys into logs or issue reports.
5. If credentials may have leaked, rotate them in the provider and Render immediately.
6. Notify affected users when required by applicable law.
