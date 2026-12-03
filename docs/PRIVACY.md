# Cloud Messaging Privacy Notice (Draft)

**Effective date:** To be set before public release  
**Contact:** nangendodennis@gmail.com

> This is a project-specific draft, not legal advice. Review it against the actual deployed code, hosting-provider terms, and applicable Kenyan data-protection requirements before treating it as the final public notice.

## 1. Who operates the service

Cloud Messaging is operated by the project owner. For privacy questions or requests, contact **nangendodennis@gmail.com**.

## 2. Information the service handles

Based on the current application implementation, Cloud Messaging processes:

- Account information: display name, email address, account identifier, and account creation time.
- Authentication information: a salted password hash. The application does not intentionally store plaintext passwords.
- Conversation information: conversation titles, participant identifiers, message text, sender identifiers/names, and message timestamps.
- Technical information: IP address as observed by the service for rate limiting, request metadata, and ordinary hosting/server logs.

Do not send highly sensitive personal, financial, health, identity-document, or confidential business information through this beta service.

## 3. Why information is used

Information is used to create and secure accounts, authenticate users, display contacts and conversations, deliver and store messages, prevent abuse, troubleshoot faults, and maintain the service.

## 4. Hosting and storage

The application is hosted using Render and stores application records in PostgreSQL. The current deployment uses a dedicated cloud_messaging schema. Hosting providers may process infrastructure and diagnostic data as part of providing their services. Consult the providers' current privacy terms for their processing details.

The current database is on a temporary free plan scheduled to expire on 1 January 2027. This is a beta service and users should not rely on it as the sole copy of important information.

## 5. Sharing

The service does not sell personal information. Conversation content is available to the participants in that conversation and may be processed by the hosting infrastructure needed to operate the service. Information may also be disclosed where required by law or to investigate credible abuse or security incidents.

## 6. Retention and deletion requests

Account and message records are stored in the database. Automated in-app account deletion is not yet available. To request account deletion or access/correction of account information, email **nangendodennis@gmail.com** from the address associated with the account and include the account display name. Do not send your password or authentication token.

Deletion requests are handled manually while the beta is being developed. Backups, if enabled, may retain copies for their stated retention period.

## 7. Security

The application uses password hashing, authenticated API access, conversation membership checks, rate limiting, and browser security headers. No internet service can guarantee absolute security. Users should use a unique password and sign out on shared devices.

## 8. Children's use

The beta is not designed for children. Do not create an account if you are not legally permitted to use the service.

## 9. Changes and contact

This notice may be updated as the service changes. Material changes should be reflected here with a revised effective date. Questions and privacy requests: **nangendodennis@gmail.com**.
