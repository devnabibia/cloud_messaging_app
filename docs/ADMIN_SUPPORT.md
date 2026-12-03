# Admin support-request review

The admin queue is available at `/admin.html`. It can list the latest 200 support, abuse, privacy, and account-deletion requests and update each request's status (`open`, `in_progress`, `resolved`, or `rejected`).

## Configure the administrator

1. Sign in to the app using the account that should administer support requests.
2. While signed in, open the browser developer console on the app and run:

   ```js
   fetch('/api/me', {
     headers: { Authorization: 'Bearer ' + localStorage.getItem('chatToken') }
   }).then(r => r.json()).then(user => console.log(user.id))
   ```

3. Copy the returned user ID and add it to the Render web service environment as `ADMIN_USER_ID`.
4. Save the environment variable and allow Render to redeploy.
5. Open `https://YOUR-APP-HOST/admin.html` in the same browser where you are signed in.

The server authorizes the administrator by the immutable account ID, not by email address. This matters because email addresses are not verified in the current app. Keep the Render dashboard access restricted and do not publish the administrator ID in public documentation.

## Limitations

- The queue is limited to the latest 200 requests.
- This is a basic review interface, not a full moderation system: it has no assignment, internal notes, audit history, attachments, or email notifications.
- Changing a request to `resolved` does not delete an account. Account deletion still requires a separate manual process.
- The application still needs verified email flows before it can safely rely on email identity or send account-security messages.
