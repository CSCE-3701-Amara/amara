# AMARA employer interview management treatment

Verdict: The manager could carry one candidate’s outcome into another row, while the phone view hid the actions needed to resolve interviews.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Employer interview manager and interviewer roster in a running production build with mocked API data. Walked candidate selection, outcome cancellation, roster pagination, and interview layouts at 375px, 640px, 768px, 1280px, and 1920px.

Score: 21/24  Task path 4 · Truth 4 · Native fit 3 · States 3 · Access 3 · Specificity 4

Performance: Not profiled.

## Noticeable

- `web/src/features/management/components/interviews.tsx` kept the outcome selection after the manager changed candidates. On narrow screens the schedule table clipped its status and action columns, and a 1280px window compressed the schedule beside the details panel.
- `web/src/features/management/components/interviewer-management.tsx` hid interviewer email and only loaded the first page. Disabled invitation and assignment buttons suggested actions were available even though they could not be used.

## Changes

- Selecting a different interview resets the outcome to “Held”; changing pages clears the selection and resets the form. The time gate updates once a minute without calling the clock during render.
- Statuses use readable labels and AMARA’s existing success and warning tones. Candidate and meeting times have clear detail labels, and outcome actions explain whether the meeting has ended.
- At phone widths, each interview becomes a labeled card with the status and action visible. At 1280px the schedule gets the full content width before the detail panel moves alongside it at wider sizes.
- The roster now shows interviewer email and account state, exposes loading and API errors, and paginates beyond the first 20 entries. Unavailable invite and assignment actions are described in text, with links to interview management and scorecard review.
- The empty schedule no longer renders unused table headings or a disabled outcome selector.

## Self-check

- Brand: Kept the warm AMARA surfaces, Funnel typography, and workspace navigation.
- Task path: Manually selected two interviews, chose candidate absence for the first, canceled, and confirmed the second returned to “Held.” Roster pagination and email links worked.
- Truth: “Awaiting availability,” “Scheduled,” “Held,” and absence outcomes match the API states. Counts come from server pagination.
- States: Confirmed a successful empty interview response renders an empty state; error/loading paths remain tied to API feedback and loading components.
- Responsive: No document overflow at 375px, 640px, 768px, 1280px, or 1920px. Status and action controls appeared in phone cards. Dark color preference keeps the intentional warm AMARA canvas.
- Detector: No findings on the four changed source and style files.
- Targeted ESLint and production build passed. Automated test suites were not run.
- Screenshots: `/tmp/amara-employer-interviews-final-1280.png`, `/tmp/amara-employer-interviews-final-375.png`, `/tmp/amara-employer-interviews-empty-375.png`, `/tmp/amara-interviewer-roster-fixed-1280.png`, and `/tmp/amara-interviewer-roster-fixed-375.png`.

## Not checked

- Real backend writes, manually triggered API loading/error states, 200% browser zoom, enlarged text settings, keyboard-only flow, screen-reader output, or performance profiling.
- An independent second visual review. The project has no `.unslop-anything/chart.md`; existing AMARA colors and type informed the treatment.
