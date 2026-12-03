# Admin support-request review

The admin queue is available at `/admin.html`. It lists up to 200 support, abuse, privacy, and account-deletion requests and lets the configured administrator change each request's status (`open`, `in_progress`, `resolved`, or `rejected`).

## Configure the administrator

1. Sign in to the app using the account that should administer support requests.
2. Open the browser developer console and run:

   ```js
   fetch('/api/me', {
     headers: { Authorization: 'Bearer ' + localStorage.getItem('chatToken') }
   }).then(r => r.json()).then(user => console.log(user.id))
   ```

3. Copy the returned user ID and add it to the Render web service environment as `ADMIN_USER_ID`.
4. Save the environment variable and allow Render to redeploy.
5. Open `https://cloud-messaging-app-i4z1.onrender.com/admin.html` in the same browser where you are signed in.

The server authorizes the administrator by immutable account ID. Restrict Render dashboard access and do not publish the administrator ID.

## Limitations

- The queue shows the latest 200 requests.
- This is a basic review interface: no assignment, internal notes, audit history, attachments, or email notifications.
- Marking a request resolved does not delete an account. Account deletion remains a separate manual process.
- Support and privacy requests should be handled promptly using the support contact in the app.
