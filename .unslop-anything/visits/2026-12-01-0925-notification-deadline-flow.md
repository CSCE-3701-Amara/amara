# Dr. Unslopovich's diagnosis

Verdict: The deadline workflow promises an email arrived when it has only entered the queue, and returning from an offer detail drops the candidate's place in the list.

Stack: Next.js 16, React 19, CSS Modules; AMARA warm neutrals with orange and green accents and Funnel Sans/Display.

Reviewed: Candidate offer list/detail and response; employer offer creation and management; assessment deadline extension; candidate, employer, and interviewer notification inboxes; interview management, availability, and scorecards. Source review plus detector scan. Authenticated pages redirect to `/login` without a session.

Score: 17/24 Outpatient  Task path 3 · Truth 2 · Native fit ~3 · States ~3 · Access ~3 · Specificity 3

Performance: Not profiled. Notification and offer lists fetch at most 20 records per page; no source-level performance issue was established.

## Critical

- [assessment-instances.tsx:61](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/management/components/assessment-instances.tsx:61) The success message says the candidate “has been notified by email,” but this response only confirms the notification record and pending email were written. The worker sends email later, and delivery can fail or be skipped. A hiring manager may assume the candidate received a message when they did not. -> Say that the AMARA inbox was updated and email delivery was queued when an address is available, or expose delivery status.

## Noticeable

- [offers.tsx:158](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/cand/components/offers.tsx:158), [offers.tsx:163](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/cand/components/offers.tsx:163) “Back to offers” always navigates to `/candidate/offers`, so returning from an offer opened on a later page loses its `offset` and the candidate's place in the list. -> Preserve the originating list query in the detail URL and return link.

## Minor

- [notification-inbox.module.css:114](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/notifications/components/notification-inbox.module.css:114) Notification fact labels such as “Due by” and “Respond by” are 11px, tracked capitals. These labels carry useful deadline context and are harder to scan at that size. The detector also flags this tracked-capitals style. -> Use sentence case with less tracking and a slightly larger body label.

## Follow-up fixes

After recording the review, the deadline and offer confirmation copy was corrected to distinguish the in-app notice from queued email delivery. Offer detail links now carry the originating list offset so “Back to offers” returns to the same page. Notification fact labels now use 12px sentence case without tracking. A follow-up privacy audit also removed candidate names from employer missed-assessment notices until identity release. Notification rows now have row-level security enabled, and the worker requires HTTPS workspace URLs in staging and production. The email claim query's PostgreSQL clause order was corrected and parsed/planned against a temporary table in a rolled-back local PostgreSQL session. Go builds, frontend TypeScript, OpenAPI parsing/references, and the detector pass; no tests were run.

## Worth keeping

- The previous review's recipient/context panel, visible request failures, workspace unread refresh, and URL-based inbox pagination are present in the current worktree.
- The notification inbox has loading, error, and successful empty states; action URLs are limited to internal paths.
- Offer response actions use a confirmation dialog and show compensation and deadline context.
- The reviewed screens use real links, buttons, labels, semantic tables, and the AMARA palette.

## Not checked

- Authenticated rendered pages, screenshots at 375/768/1280/1920, dark appearance, keyboard walkthroughs, 200% zoom, large text, and screen-reader behavior: role routes redirect to login and no authenticated session was available.
- Runtime behavior and performance profiling.
- `.unslop-anything/chart.md` is absent; the brand and workflows were inferred from source.
