# AMARA candidate journey follow-up

Verdict: The active stage was already clear from its green border; the extra glow added decoration, not information.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Candidate application progress with an active assessment and a locked interview stage, at 1280px and 375px using mocked API data. Compared before and after active-stage styling; both sizes remained free of document-level horizontal overflow. No tests run.

Score: 22/24 Discharged  Task path 4 · Truth 4 · Native fit 3 · States 4 · Access ~3 · Specificity 4

Performance: Not profiled.

## Minor

- `web/src/features/cand/components/candidate-pipeline.module.css:54` The active-stage green border and thicker leading edge already identified the current stage, while a pale green shadow repeated the same signal. Removed the shadow and kept the semantic border treatment.

## Worth keeping

- Stage dependencies, current/upcoming states, assessment action, and the horizontal journey map remain intact. The active stage is still distinct without a colored glow.
- `web/src/features/cand/components/assessment-input.tsx:68` The project-wide detector flagged the response textarea as placeholder-only, but the preceding “Your answer” label is explicitly associated through `htmlFor` and the matching textarea `id`. This is a detector false positive; no duplicate label was added.

## Self-check

- Brand: Existing AMARA palette and stage layout remain unchanged; green still identifies the active hiring stage.
- Task path: The active stage keeps its existing continue action and destination.
- Containers and colors: Only a redundant shadow was removed; stage cards, link colors, and state labels are unchanged.
- Detector: No styling hit remains in the changed CSS. One false positive remains on the correctly labeled answer textarea.
- Visual walkthrough: Before/after screenshots at 1280px and 375px: `/tmp/amara-candidate-journey-before-1280.png`, `/tmp/amara-candidate-journey-after-1280.png`, `/tmp/amara-candidate-journey-before-375.png`, `/tmp/amara-candidate-journey-after-375.png`.

## Not checked

- Keyboard-only navigation, screen-reader output, dark appearance, 768px and 1920px layouts, 200% zoom, large text, backend behavior, and performance profiling.
- The project has no `.unslop-anything/chart.md`; existing AMARA colors informed the treatment.
