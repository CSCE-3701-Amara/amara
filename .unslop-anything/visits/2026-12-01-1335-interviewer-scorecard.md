# AMARA interviewer scorecard treatment

Verdict: The scorecard could show a false status while its interview was still loading, and it let interviewers open submission with no usable rubric.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Interviewer scorecard at 1280px and 375px using mocked API data. Delayed interview data, inspected an incomplete scorecard, completed a scorecard, loaded an interview without a rubric, and saved a draft while delaying its refresh. No automated test suites run.

Score: 22/24  Task path 4 · Truth 4 · Native fit 3 · States 4 · Access 3 · Specificity 4

Performance: Not profiled.

## Noticeable

- `web/src/features/management/components/interview-scorecard.tsx` showed “Scorecards are available after a meeting is confirmed” before the interview request resolved. A held interview with no rubric also left Submit enabled, even though the API requires a rating for every criterion and a recommendation. Gate edits on loaded resources, explain the real interview state, and only allow submission when all required data is present.
- Draft refresh cleared the active `useApiResource` result, which remounted the form with blank defaults during the read. Preserve the last saved response while the refreshed data loads and lock editing during the save/read cycle.

## Changes

- The loading state has specific copy. Status guidance now appears only after the interview, draft, and rubric are loaded.
- Edit controls stay disabled during resource loads, API errors, and saves. Browser unload receives the shared unsaved-change warning.
- Submission stays disabled until every rubric criterion has a rating from 1 to 5 and the written recommendation is non-empty. The UI explains what is missing, and the submit handler checks again before calling the API.
- A missing rubric now explains that private notes can still be saved while scorecard submission is unavailable.
- The last loaded draft remains visible during a refresh instead of remounting to blank form fields.

## Self-check

- Brand: Kept AMARA's existing warm surfaces, workspace frame, type, rubric layout, and private-notes treatment.
- Task path: Interviewers can save a draft and private notes, then submit a complete scorecard after a held outcome.
- Truth: The page no longer reports an interview state it has not loaded. Submission guidance follows the API's required criteria and recommendation.
- States: Mocked walkthrough covered delayed loading, incomplete and complete drafts, no rubric, and a draft refresh. A complete previously saved scorecard was recognized as ready to submit. During a delayed refresh, values remained visible and controls stayed disabled.
- Detector: The changed scorecard file produced no findings.
- Targeted ESLint and production build passed. Automated test suites were not run.
- Visual walkthrough: Light appearance at 1280px and 375px; no document-level horizontal overflow. Screenshots: `/tmp/amara-interviewer-scorecard-complete-1280.png` and `/tmp/amara-interviewer-scorecard-complete-375.png`.

## Not checked

- Real backend writes, keyboard-only navigation, screen-reader output, dark appearance, 768px and 1920px layouts, 200% zoom, large text, or performance profiling.
- Internal sidebar navigation with a dirty draft; the shared hook warns on browser unload, while this pass did not add an in-app route confirmation.
- An independent second visual review. The project has no `.unslop-anything/chart.md`; the current AMARA palette and type informed this pass.
