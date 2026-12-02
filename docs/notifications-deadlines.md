# Notifications and deadline management

## Goal
Make time-sensitive candidate, interviewer, and employer work visible in the product and reliably deliver email reminders through the existing SMTP relay. Notifications are durable records; email failure never hides or rolls back an in-app alert or business decision.

## User workflows
- Candidates see assessment due times, confirmed interview reminders, offer response reminders, and offer expiry/results in their notification inbox and email.
- Interviewers see assigned interview reminders and pending scorecard deadlines in their inbox and email.
- Hiring teams see missed assessments, interview/scorecard follow-up, offer responses, and offer expiry in their inbox and email.
- Each alert links to the relevant application, interview, assessment, or offer screen. Users can mark one or all alerts read.
- Hiring teams can browse a company-scoped, paginated list of assessment attempts without knowing an application ID; notification links can filter that list to the relevant application. Only in-progress attempts can be extended.
- Hiring managers can extend an offer response deadline before expiry. The extension is auditable and replaces obsolete reminders.

## Delivery and email design
- Persist each notification and its email delivery state in PostgreSQL before delivery. A worker claims due email rows with `SKIP LOCKED`, retries transient errors with bounded backoff, and stops after three attempts. In-app rows remain available regardless of delivery outcome. Email delivery state and recipient addresses are protected by row-level security, with no client-facing policies.
- The hiring team receives an in-app alert when email delivery for a hiring decision uses all three attempts. The alert links to the application or offer and keeps the recipient address and email provider response private.
- Stale reminder cleanup leaves an in-flight email claim intact and preserves sent/failed delivery history. SMTP response text is redacted from application logs and stored delivery errors because relays can echo recipient addresses.
- An event key makes every reminder and lifecycle notice idempotent. Reminder keys include the current deadline/schedule so rescheduling or extending does not duplicate current alerts.
- Use responsive, table-based HTML with inline styles, AMARA’s forest green, warm cream, and orange accent; include a clear event/deadline panel and one accessible CTA. Always include a useful plain-text alternative and escape every dynamic value.
- Use the configured SMTP provider. No Google Cloud, new mail provider, or notification preference service is required.

## Reminder rules
- Assessments: candidate reminders at 48h, 24h, 12h, 6h, and 1h before the active attempt deadline. If a worker outage skips windows, enqueue only the nearest still-relevant reminder. Do not remind completed/missed attempts.
- Interviews: candidate and assigned interviewers at 24h and 1h before a confirmed start. Schedule identity includes the current start time so old reminders cannot survive a reschedule.
- Scorecards: remind assigned interviewers at 24h after a held interview; at 48h alert the interviewer and owning hiring team if still pending. Suppress reminders for submitted/waived scorecards.
- Offers: candidate reminder at 24h before response deadline. At expiry, atomically mark pending offers expired and notify candidate and hiring team. A response, withdrawal, or extension before expiry wins races with the worker.
- Missed assessments notify the owning hiring team after the existing assessment worker records the missed state.
- A missed assessment attempt is closed and the pipeline automatically rejects its application. The notice must describe that recorded outcome; it must not say the candidate is on hold or offer an extension that the closed attempt cannot accept.

## Contracts and authorization
- `GET /v1/notifications?limit=&offset=` returns only the authenticated account’s alerts, unread count, and pagination.
- `GET /v1/assessment-instances?limit=&offset=&applicationId=` returns only the authenticated hiring company’s assessment instances, with a reliable total and no candidate name. The application filter is optional.
- `POST /v1/notifications/{notificationId}/read` marks one owned alert read; `POST /v1/notifications/read-all` marks all owned alerts read.
- Recipient identity is `(account_type, account_id)`; company, candidate, and interviewer records are never mixed. Notification links are relative paths from trusted templates.
- Employer-facing notification bodies use the pipeline's anonymous identifier until the corresponding identity reveal record exists.
- Offer response deadlines are checked against server time under a row lock. Late responses, withdrawals, and extensions conflict; extension history stores old/new deadlines, actor, timestamp, and reason.

## Implementation boundaries
- Reuse the existing 15-second worker and SMTP configuration. The posting archiver also runs from the worker, so application closing dates do not depend on a user opening the feed.
- Require HTTPS for `WEB_APP_URL` in staging and production so email actions always point to the secure workspace.
- PostgreSQL stores the notification outbox and delivery history. Authorized API routes supply the workspace inbox, and the worker processes due reminders and email deliveries.
- Reuse existing pipeline attempt deadlines and live-interview schedule/assignment records. Do not introduce per-user preferences, SMS, push, or a second provider in this release.
- The [integration verification report](integration-verification-2026-12-02.md) records the scope of the automated checks and limits of provider verification.

## Acceptance criteria
- Every due reminder is created once and is scoped to its intended account; read state is private to that account.
- Email includes branded HTML and a text alternative, and retried delivery cannot create a second in-app alert.
- Assessment, interview, scorecard, and offer reminders stop when their source state is no longer eligible.
- Offer expiry/extension and candidate response are atomic with respect to the deadline.
- The notification inbox is reachable from candidate, employer, and interviewer navigation and works on narrow screens.
