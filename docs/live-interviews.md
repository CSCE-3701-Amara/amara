# Live interviews

Live interview stages create an interview and its interviewer assignments when
the stage becomes available. Interviewers connect Google accounts and publish
availability; candidates confirm one offered slot from the shared windows.
The hiring company's connected account hosts the Calendar event when available;
otherwise the first assigned interviewer with a connected account hosts it.
Google Calendar creates the Meet conference and sends event invitations to the
candidate and assigned interviewers. Scorecards and notes are private to
assigned interviewers and the hiring company.

## Google setup

Google integration is optional at API startup. Without credentials, interview
records, scorecards, and availability remain available; connecting accounts and
confirming meetings return a clear not-configured response.

To enable it:

1. Create a Google Cloud project and enable the Google Calendar API.
2. Configure the OAuth consent screen for the intended audience and add the
   Calendar events, Calendar free/busy, and verified-email scopes.
3. Create a Web application OAuth client. Set
   `GOOGLE_OAUTH_REDIRECT_URL` to the public web app URL
   `https://<web-app-host>/v1/google-calendar/callback` and add that exact URL
   to the OAuth client's authorized redirects. The web app must proxy this path
   to the API so the signed-in account session reaches the callback.
4. Add these secrets to the API environment:
   - `GOOGLE_OAUTH_CLIENT_ID`
   - `GOOGLE_OAUTH_CLIENT_SECRET`
   - `GOOGLE_OAUTH_REDIRECT_URL`
   - `GOOGLE_TOKEN_ENCRYPTION_KEY` (base64 encoding of 32 random bytes)
   - `WEB_APP_URL` (the application origin used after OAuth completes)
5. Apply the live interview integration migration before deploying the API.
   Interviewers then connect Google accounts from Interview Availability.

Use different OAuth clients and encryption keys for development, staging, and
production. Keep the OAuth client secret and encryption key in the deployment
secret manager. Do not put either value in `.env.example`, source control, or
browser code. Removing an account connection deletes the locally stored refresh
token; users can also revoke the app in their Google account settings.

## Calendar behavior

Other assigned interviewers and the candidate are invited, and guest lists are
hidden from other attendees. Booking checks the organizer's free/busy calendar
again before creating or moving an event. Stable event IDs let retries recover
an event if Google succeeded but the database transaction did not. The
application also sends confirmation and reschedule notices through the existing
SMTP provider. Google Calendar sends its normal event invitations as well.
