# AMARA employer hiring review

Verdict: The hiring review screens reported unavailable views even after successful data loads, permitted oversized finalist comparisons, and hid key shortlist columns on phones.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Employer applications, finalist shortlist and score ranking, comparison, and application scorecard. Dashboard behavior was checked against the runtime response contract. Mocked browser flow covered successful and empty responses, planned endpoint 404, candidate selection, comparison navigation, and scorecard identity copy at 375px and 1280px.

Score: 21/24  Task path 4 · Truth 4 · Native fit 3 · States 3 · Access 3 · Specificity 4

Performance: Not profiled.

## Noticeable

- A global unavailable notice made successful application, finalist, comparison, and scorecard views look broken. Tables also remained visible during empty and planned-endpoint responses.
- A shortlist could select more than the comparison API's four-candidate maximum, while the link silently dropped extra selections. The comparison query also used repeated parameters despite the API contract requiring a comma-separated `applicationIds` value.
- Invalid comparison routes still made requests with zero or one candidate. On phones, shortlist selection and offer actions could be clipped by the table layout.
- The rejection confirmation ended in an unavailable message, and the ranking screen exposed a disabled save button with no explanation.

## Changes

- Tie unavailable messaging to actual 404 responses; preserve the dashboard's explicit notice for offer counts, which remain unavailable.
- Gate tables and empty states on request success, with separate copy for empty applications, finalists, comparisons, scorecards, and pipeline stages.
- Limit finalist selection to four and explain the 2–4 selection requirement. Encode comparison IDs according to the OpenAPI contract, reject invalid comparison routes before fetching, and preserve selection when returning to the shortlist.
- Turn shortlist, application, scorecard, and dashboard tables into labeled cards on narrow screens; keep comparison as a horizontally scrollable table with a visible hint.
- Remove dead-end rejection and ranking actions, show score order accurately, use readable stage statuses, and only claim candidate identity is hidden when it is hidden.
- Keep the AMARA palette and typography, using the shared orange token for the shortlist note accent.

## Self-check

- Brand: Kept AMARA's warm surfaces, Funnel typography, and existing workspace components.
- Task path: Selected four finalists, confirmed a fifth could not be selected, compared all four via one comma-separated API parameter, then returned and confirmed the selections persisted.
- Truth: Successful responses no longer show unavailable warnings; empty and 404 responses show distinct states. Invalid comparison routes issue no request. Scorecard identity copy reflects the actual response.
- Responsive: Application and comparison views fit 375px without document overflow; finalist rows use labeled cards with selection and offer actions available.
- Targeted ESLint and production build passed. Detector reported no findings. Automated test suites were not run.
- Screenshots: `/tmp/amara-employer-applications-fixed-1280.png`, `/tmp/amara-employer-applications-fixed-375.png`, `/tmp/amara-employer-comparison-fixed-1280.png`, and `/tmp/amara-employer-comparison-fixed-375.png`.

## Not checked

- Real backend writes, live dashboard behavior in a browser, keyboard-only use, screen-reader output, 200% zoom, enlarged text settings, or performance profiling.
