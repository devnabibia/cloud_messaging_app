# Transactional Email Setup (Free Tier)

Cloud Messaging has not yet completed email verification or password-reset delivery. The following is the intended free-tier setup; adding these credentials alone does not enable email until the application email workflows are implemented and deployed.

## Provider

Use [Resend](https://resend.com/), which currently advertises a free plan with up to 3,000 transactional emails per month and a daily limit of 100. Limits and eligibility can change; check the provider's [current pricing](https://resend.com/pricing).

## Account and sending domain

1. Create a Resend account using **nangendodennis@gmail.com**.
2. Add a sending subdomain you control, preferably mail.nabibia.co.ke if you control the DNS for nabibia.co.ke.
3. Copy the exact SPF/DKIM DNS records shown by Resend into your DNS provider. Do not guess record names or values.
4. Wait for Resend to verify the domain.
5. Create an API key with the minimum permissions required for sending.
6. Store the key only in Render environment variables. Never commit it to GitHub or send it in chat.

Suggested sender after domain verification:

Cloud Messaging <noreply@mail.nabibia.co.ke>

Do not use a Gmail address as the From address for a custom application domain. A verified sending domain is needed for normal production delivery. Before domain verification, Resend's default sender is suitable only for restricted testing.

## Planned environment variables

- RESEND_API_KEY: secret API key from Resend.
- EMAIL_FROM: verified sender, for example Cloud Messaging <noreply@mail.nabibia.co.ke>.
- SUPPORT_EMAIL: nangendodennis@gmail.com.

These are documented configuration names for the planned integration; the current deployed app does not yet send verification or reset emails.

## Required application work

Before enabling the workflows, implement single-use, expiring verification and password-reset tokens; store only token hashes; avoid account enumeration; rate-limit requests; invalidate reset tokens after use; and send HTTPS links using the public app origin. Never put passwords or raw API keys in email content.
