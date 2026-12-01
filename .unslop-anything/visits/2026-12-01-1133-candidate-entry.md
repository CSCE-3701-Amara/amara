# AMARA frontend treatment

Verdict: The candidate role feed now keeps its place and filters, while failed list requests no longer pretend to be empty.

Stack: Next.js 16, React 19, CSS Modules; responsive web app and public landing page.

Reviewed: Public landing and sign-in screens, candidate opportunity feed, workspace navigation, and loading/error/empty states in employer assessment and management lists. The public screens were viewed at 375, 768, 1280, and 1920px; candidate feed at 375, 640 (200% desktop zoom), and 1280px. The feed used mocked role data for interaction review; workspace API calls were unavailable locally. Keyboard navigation, query navigation, reload, and browser back were manually checked. No tests run.

Score: 22/24 Discharged  Task path 4 · Truth 4 · Native fit 4 · States 3 · Access 3 · Specificity 4

Performance: Not profiled. The candidate feed requests a cursor page of up to 20 roles; no performance conclusion was drawn.

## Changes

- Candidate opportunity feed: active search and filters now live in the URL and restore on reload; browser back restores previous filters and page; previous/next controls describe the cursor-page behavior; counts say how many roles are shown on the current page; users can clear filters; role descriptions appear when supplied.
- Candidate workspace: added the `Suspense` boundary required by the URL-backed feed.
- Employer assessment and management lists: failed requests no longer also show empty-result or missing-rubric messages.
- Public entry and workspace chrome: replaced the landing hero's fixed desktop height with viewport-aware layout, removed a repeated role label on sign-in, and removed decorative dots and tracked capitals from workspace navigation while preserving AMARA's orange/lime roles, type, and active navigation treatment.

## Worth keeping

- AMARA's warm palette and typography remain recognizable; orange marks actions and green continues to signal positive states.
- Search stays above the candidate feed and filters stay beside the results on desktop, then reflow on narrow screens.
- Semantic links, buttons, labels, visible focus, and browser URL navigation remain in place.
- The candidate feed had no horizontal overflow at the reviewed sizes. Public pages remained usable at 200% zoom.

## Self-check

- Cover the logo: the orange hero, AMARA type, and hiring-specific copy still identify the product.
- Neighbor test: hiring software could share the broad layout, but the AMARA color roles, typography, and candidate-to-hiring-team language retain its identity.
- Containers: no broad card rewrite; existing structure was retained where it carries content.
- Color and dots: orange and green retain their action/state meanings; decorative navigation dots were removed.
- Task: the primary search remains at the top, with filters next to the results; keyboard stops and focus were checked on public entry and sign-in.
- Detector: 14 changed files scanned, no findings. The earlier whole-project scan's assessment-answer placeholder hit was a false positive because a visible associated label exists; the pipeline's green active-stage ring conveys state.
- Fresh look: the visual reviewer found the pages read as AMARA and that role descriptions improve scanability. The only reported overlay was Next.js's development-only cache indicator; no product change was needed.

## Not checked

- Performance profiling, screen-reader output, largest text settings, full authenticated workflows against a running backend, and a real dark theme. The product declares a light color scheme; dark-preference captures remained light. Screenshots were saved under `/tmp/amara-unslop-after/` and are not committed.
