# Transactional email setup

Cloud Messaging uses Resend for account verification and password reset messages.

## Provider and sender

- Resend account: **nangendodennis@gmail.com**
- Verified sending domain: **mail.nabibia.co.ke**
- Sender: `Cloud Messaging <noreply@mail.nabibia.co.ke>`
- Support contact: `nangendodennis@gmail.com`

The Resend API key must remain private. Store it only in the Render service environment and never commit it to GitHub or paste it into chat.

## Render environment

Set these variables on the `cloud-messaging-app-i4z1` web service:

- `RESEND_API_KEY`: your private Resend API key.
- `EMAIL_FROM`: `Cloud Messaging <noreply@mail.nabibia.co.ke>`.
- `APP_BASE_URL`: `https://cloud-messaging-app-i4z1.onrender.com`.
- `SUPPORT_EMAIL`: `nangendodennis@gmail.com`.

Changing environment variables causes Render to restart or redeploy the service. The app reads these settings at runtime.

## Implemented email flows

- Registration creates an unverified account and sends a verification link.
- Verification links expire after 24 hours and are single-use.
- Unverified accounts cannot sign in. The sign-in screen provides a resend-verification action.
- Password-reset requests return the same response whether or not an account exists.
- Password-reset links expire after 30 minutes and are single-use. Completing a reset invalidates other outstanding reset tokens for that account.
- Only SHA-256 hashes of random one-time tokens are stored in PostgreSQL.
- Tokens are stored in the isolated `cloud_messaging` schema.

Existing accounts are migrated with `email_verified = TRUE` so current users are not locked out. New registrations require verification.

## Testing after deployment

1. Register using an email inbox you can access.
2. Confirm the verification email arrives and its link opens the app's verification page.
3. Sign in after verification.
4. Use **Forgot password?**, request a reset, and follow the link in the email.
5. Set a new password and sign in with it.

Check the Render service logs if delivery fails. Do not expose API keys, verification links, or reset links in logs or screenshots.

Resend plan limits and eligibility can change; check [Resend pricing](https://resend.com/pricing). The application does not require a paid Resend plan by design.
