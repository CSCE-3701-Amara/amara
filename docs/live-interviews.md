# Live interviews

Live interview stages create an interview and its participant assignments when
the stage becomes available. The hiring manager can assign themselves alongside
staff interviewers. Assigned participants publish availability, and the
candidate selects an offered slot from their shared windows.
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
4. Add these settings to the API and worker environments:
   - `GOOGLE_OAUTH_CLIENT_ID`
   - `GOOGLE_OAUTH_CLIENT_SECRET`
   - `GOOGLE_OAUTH_REDIRECT_URL`
   - `GOOGLE_TOKEN_ENCRYPTION_KEY` (base64 encoding of 32 random bytes)
   - `WEB_APP_URL` (the application origin used after OAuth completes)
5. Apply the live interview migrations before deploying the API and worker.
   Interviewers connect Google accounts from Interview Availability. Hiring
   managers can connect from Employer Interviews.

Use different OAuth clients and encryption keys for development, staging, and
production. Keep the OAuth client secret and encryption key in the deployment
secret manager. Do not put either value in `.env.example`, source control, or
browser code. Removing an account connection deletes the locally stored refresh
token; users can also revoke the app in their Google account settings.

## Local end-to-end verification

For a local browser run, use `localhost` consistently. Add this exact redirect
URI to the development OAuth client's authorized redirects:

```text
http://localhost:3000/v1/google-calendar/callback
```

In the Infisical `dev` environment at `/backend`, set:

```text
WEB_APP_URL=http://localhost:3000
GOOGLE_OAUTH_REDIRECT_URL=http://localhost:3000/v1/google-calendar/callback
```

Keep the development client ID, client secret, and token encryption key in that
same environment. Add each Google account you will use to the OAuth consent
screen's test users. Open the app as `http://localhost:3000` throughout the
flow; using `127.0.0.1` in the browser creates a different cookie host and can
break the authenticated OAuth callback.

The app uses the Supabase project linked by the CLI for persistent data, even
when the API and web app run on your machine. Confirm the link points to the
development project, then apply the migration before starting the app:

```sh
supabase link --project-ref=<development-project-ref> # only if this checkout is not linked
infisical run --env=dev --path=/backend -- supabase db push
```

This pushes migrations to the linked remote Supabase database; it does not
start a local database. If the Supabase CLI asks for a database password, use
the password for that development project. For the complete local runtime,
start the API, web app, and email worker under the same Infisical environment:

```sh
infisical run --env=dev --path=/backend -- docker compose up --build
```

Then use real test accounts and verify the whole flow:

1. Sign in as a company user or interviewer and connect Google Calendar from
   Interview Availability or Employer Interviews. Confirm the UI shows the
   Google account as connected.
2. Publish a pipeline with a live interview stage, create or use a candidate
   application that reaches it, and publish interview availability.
3. Sign in as that candidate, choose an offered time, and confirm the
   interview. Check the organizer's Google Calendar for the event and Meet
   link, and confirm Google sent invitations to the candidate and assigned
   interviewers.
4. Reschedule the interview and check that the Calendar event and invitations
   reflect the new time.
5. Check the candidate test mailbox for the separate AMARA confirmation or
   reschedule email sent through SMTP. Calendar invitations come from Google;
   AMARA's notification is sent by the worker through the configured SMTP
   provider.

The API accepts booking requests before the worker creates or recovers the
Calendar event. Google may return an event before its Meet conference details
are ready. The worker polls Google for the link, then retries failed requests up
to three times within 15 minutes using the same event ID. If the request cannot
be confirmed, AMARA asks the candidate and assigned participants to choose
another time through in-app and email notifications. Use test mailboxes and a
development calendar for this walkthrough.

## Calendar behavior

Other assigned interviewers and the candidate are invited, and guest lists are
hidden from other attendees. Booking checks the organizer's free/busy calendar
again before creating or moving an event. Stable event IDs let retries recover
an event if Google succeeded but the database transaction did not. The
application also sends confirmation and reschedule notices through the existing
SMTP provider. Google Calendar sends its normal event invitations as well.
