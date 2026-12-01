# AMARA live interview scheduling treatment

Verdict: The scheduling UI could mistake a failed or empty response for the same state, and its phone calendar split dates into separate digits.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Interviewer availability and candidate interview booking at 375px, 640px, 768px, 1280px, and 1920px using mocked API data. Walked through initial selection, changing interviews with unsaved edits, canceling/discarding, saving, no available candidate times, an availability API error, booking readiness, and a confirmed interview. Emulated a dark color preference; the product kept its warm light appearance. No automated test suites run.

Score: 22/24  Task path 4 · Truth 4 · Native fit 3 · States 4 · Access ~3 · Specificity 4

Performance: Not profiled.

## Noticeable

- `web/src/features/management/components/interview-availability.tsx` fetched availability both through `useApiResource` and a second manual request when selecting an interview. A delayed manual response could overwrite edits. Use the resource hook as the single read path; protect local edits when switching interviews, block saving after a failed read, and show distinct loading, empty, and saved states.
- `web/src/features/cand/components/interview.tsx` showed “No interview slots can be loaded yet” during both loading and API errors. It also displayed a join link for any response containing one and showed booking and reschedule actions together for every status. Distinguish available, failed, empty, pending, confirmed, and completed states, and keep actions aligned with the interview status.
- `web/src/shared/ui/calendar.module.css` allowed two-digit dates to wrap because the booking panel's `overflow-wrap:anywhere` style was inherited by calendar cells. Keep dates on one line.

## Changes

- Interview selection now uses only the keyed availability resource request. Switching after edits opens the existing confirmation dialog; canceling keeps the edits. Browser navigation also receives the shared unsaved-change warning.
- The interviewer availability editor shows assignment loading, no-assignment, choose-an-interview, and saved-availability states. It hides the editor during load or error, disables saving until the saved state is known, prevents edits while saving, clears stale errors while editing, and confirms a successful save.
- Candidate booking distinguishes a successful empty response from loading and request failure. Empty copy says no interview times are available instead of claiming the interviewers shared nothing.
- Candidate-facing status copy is readable. Pending interviews do not show a meeting link; confirmed interviews show their local scheduled time and join link. Booking and rescheduling controls now match the interview status, and completed interviews no longer show booking controls.
- Calendar dates stay together on narrow screens and use tabular numerals.

## Self-check

- Brand: Kept AMARA's existing warm palette, workspace navigation, typography, and calendar styling.
- Task path: The interviewer can add, remove, and save availability; the candidate can select a date and time, confirm, or reschedule where the current status allows it.
- Truth: Failed availability requests no longer appear as empty schedules. Pending status no longer exposes a meeting link. Confirmation is reported only after the save returns successfully.
- States: Mocked walkthrough covered loading, no interviewer assignments, no candidate choices, API failure, pending confirmation, confirmed scheduling, and successful availability save.
- Detector: Three changed frontend files produced no findings.
- Targeted ESLint and production build passed. Automated test suites were not run.
- Visual walkthrough: No document overflow at 375px, 640px, 768px, 1280px, or 1920px. Two-digit dates remained intact at 375px. Selection enabled confirmation; pending did not show a join link; confirmed showed the scheduled time and reschedule action. Dark preference left the warm light surface unchanged. Screenshots: `/tmp/amara-interviewer-availability-fixed-1280.png`, `/tmp/amara-interviewer-availability-fixed-375.png`, `/tmp/amara-candidate-interview-available-1280.png`, `/tmp/amara-candidate-interview-available-375.png`, `/tmp/amara-candidate-interview-768.png`, and `/tmp/amara-candidate-interview-1920.png`.

## Not checked

- Real Google Calendar or backend behavior; keyboard-only navigation, screen-reader output, 200% browser zoom, large text, completed-interview rendering, or performance profiling.
- An independent second visual review.
- The project has no `.unslop-anything/chart.md`; the existing AMARA palette and type informed this pass.
