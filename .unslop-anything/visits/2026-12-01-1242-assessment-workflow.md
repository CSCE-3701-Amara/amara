# AMARA assessment workflow treatment

Verdict: The candidate result screen asked an endpoint that does not exist for fields the backend does not return.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Candidate result and availability screens at 1280px and 375px with mocked API data; inspected released, pending review, and no-result states. Also reviewed the assessment library search state and behavioral question editor at desktop and mobile sizes. No tests run.

Score: 22/24 Discharged  Task path 4 · Truth 4 · Native fit 3 · States 4 · Access ~3 · Specificity 4

Performance: Not profiled.

## Noticeable

- `web/src/features/cand/components/assessment.tsx:93` The result page requested an unregistered instance endpoint and expected a score, disclosure date, and feedback fields that the API does not expose. Read the application results endpoint and render its disclosure-aware `pending` / `evaluated`, `outcome`, and `feedback` contract.
- `web/src/features/cand/components/application-detail.tsx:51` and `web/src/features/cand/components/candidate-pipeline.tsx:211` Submitted assessments still opened the availability view. Route submitted and graded states to results; keep active attempts on availability and identify missed assignments clearly.
- `web/src/features/cand/components/assessment-state-views.tsx:12` The result view called undisclosed results available and promised a numeric score the API never sends. Distinguish review, awaiting release, released outcome, and missing result without inventing a score.

## Minor

- `web/src/features/invw/components/module-studio.tsx:234` A search with no matches left the assessment table blank. Show an explicit no-match state with a clear-filters action.
- `web/src/features/invw/components/module-studio.tsx:1282` The setup heading did not identify the selected assessment type. Use the chosen type in the page title.
- `web/src/features/invw/components/question-bank.tsx:160` Behavioral evaluation guidance displayed literal `\\n` sequences instead of separate placeholder lines. Render the newline string as a JavaScript expression.

## Changes

- Candidate result reads now use `GET /v1/applications/:application_id/assessments/results`, select the current assessment from `items`, and show real released outcome and feedback fields.
- Feedback sections appear only when released feedback has actual content, avoiding an empty reviewer panel when the API returns empty arrays.
- Candidate links share one status-to-destination mapping. Submitted, pending-grading, and scored instances open results; available and active instances open the assignment view; missed instances show an expired status. Missing application context and missing result records have explicit recovery actions.
- Availability copy now names the pipeline stage and job, and explains expired deadlines accurately. Returning from an assessment goes to the application when its ID is known.
- Assessment library filtering now reports no matches and can clear filters. Setup headings identify the module type, and behavioral editor examples display on separate lines.
- Updated the existing browser fixture and design coverage row to match the application-level results contract.

## Self-check

- Brand: AMARA's warm palette, typography, and workspace navigation remain intact; no new visual identity or dependency was introduced.
- Task path: Application and pipeline assessment links now reflect the instance status and the result endpoint's application context.
- Truth: Numeric scores and disclosure timestamps were removed from candidate output because the backend contract does not provide them.
- States: Released, pending review, evaluated-but-unreleased, no submitted result, missing application context, missed deadline, and no-match library states are explicit.
- Detector: Eight changed frontend files produced no findings.
- Build and targeted lint both passed. Automated test suites were not run.
- Visual walkthrough: Released results were inspected at 1280px and 375px; neither showed horizontal overflow. Mocked pending and no-result states rendered their expected copy and controls. A non-passing outcome did not use the positive success treatment, and empty feedback data did not create a blank panel. Screenshots: `/tmp/amara-assessment-result-1280.png`, `/tmp/amara-assessment-result-375.png`.
- Earlier screenshots from this treatment pass: `/tmp/amara-assessment-library-no-match.png`, `/tmp/amara-behavioral-editor-1280.png`, and `/tmp/amara-behavioral-editor-375.png`.

## Not checked

- Live backend or database behavior, keyboard-only flow, screen-reader output, dark appearance, 768px and 1920px layouts, 200% zoom, large text, and performance profiling.
- A before screenshot for the exact result state and an independent second visual review.
- The project has no `.unslop-anything/chart.md`; its existing AMARA palette and typography informed the treatment.
