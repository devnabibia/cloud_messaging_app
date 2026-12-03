# Cloud Messaging Operations

## Support contact

Support, privacy requests, abuse reports, and account deletion requests: **nangendodennis@gmail.com**.

## Current hosting limitations

- Render web service is on the free plan and may spin down after inactivity.
- The current PostgreSQL instance is on the free plan and is scheduled to expire on **1 January 2027**.
- Do not assume that the database has automated backups. The scheduled GitHub Actions workflow in this repository creates a weekly export of only the cloud_messaging schema when the repository secret DATABASE_URL is configured.
- Workflow artifacts are retained for 30 days. This is a temporary recovery aid, not a substitute for durable off-site backups.
- The app is a single-instance deployment. Do not scale horizontally until WebSocket fan-out is coordinated.

## Configure the free backup workflow

1. In the GitHub repository, open **Settings → Secrets and variables → Actions**.
2. Add a repository secret named DATABASE_URL containing the PostgreSQL connection string.
3. Run **Actions → PostgreSQL schema backup → Run workflow** once and confirm that the run succeeds and contains a downloadable artifact.
4. Check the weekly scheduled runs.
5. Periodically download an artifact and rehearse restoring it to a separate test database. Never test a restore against the production database.

The workflow exports only cloud_messaging, not other schemas in the shared PostgreSQL database.

## Health monitoring

The scheduled health-check workflow requests /health. GitHub Actions records failures in the Actions tab. Configure GitHub notification preferences for workflow failures if you want email notifications. This is basic monitoring, not an uptime SLA or an on-call alerting system.

## Incident checklist

1. Check Render service events and logs.
2. Check the latest GitHub Actions health-check and backup runs.
3. Confirm the database is reachable before restarting or changing configuration.
4. Do not print or paste DATABASE_URL, JWT_SECRET, or email API keys into logs or issue reports.
5. If credentials may have leaked, rotate them in the provider and Render immediately.
6. Notify affected users when required by applicable law.
