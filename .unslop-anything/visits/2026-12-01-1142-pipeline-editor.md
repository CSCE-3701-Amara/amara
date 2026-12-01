# AMARA pipeline editor treatment

Verdict: The editor used to show an empty canvas before it knew whether the saved graph had any stages.

Stack: Next.js 16, React 19, CSS Modules; responsive web app.

Reviewed: Employer pipeline designer at 1280px and 375px with mocked pipeline data. Delayed the graph response to inspect the loading state, then inspected the loaded editor and checked horizontal overflow. No tests run.

Score: 21/24 Discharged  Task path 3 · Truth 4 · Native fit ~3 · States 4 · Access ~3 · Specificity 4

Performance: Not profiled.

## Noticeable

- [dag-editor.tsx:357](/home/ziadeliwa/AUC/csce-3701-software-engineering/amara/web/src/features/invw/components/dag-editor.tsx:357) The editor showed its initial zero-stage graph before the graph request had returned, so a slow response could look like a genuinely empty pipeline. -> Keep the canvas hidden until the saved graph is loaded, show a specific loading message, and offer retry after a failed graph read.

## Changes

- The pipeline request and graph request now show distinct loading messages.
- The editor canvas stays hidden until the graph has loaded successfully.
- Graph-load failures now have a retry action; the existing save/publish error state stays separate from graph-load errors.
- Shared `BusyState` accepts a message override while preserving its existing default for other screens.
- On phones, Save and Publish now sit side by side in their own toolbar row; an empty assessment stage says “No modules selected.”

## Self-check

- Cover the logo: the warm workspace palette and AMARA hiring language remain visible in the editor.
- Neighbor test: the editor's stage graph and candidate-journey language make the screen specific to hiring pipelines.
- Containers: unchanged; the canvas and stage inspector remain separate working areas.
- Color and dots: green still signals valid/positive state and orange identifies stage/action emphasis.
- Task: the editor's add, save, publish, validation, and navigation controls stay in their existing locations.
- Detector: the two changed files produced no findings.
- Fresh look: the reviewer confirmed Save and Publish are now clear side by side on mobile. It noted the one-stage fixture looked generic and its zero-module label was awkward; the label now says “No modules selected.” Screenshots show the specific graph-loading message and no horizontal overflow at 375px.

## Not checked

- Real backend behavior, graph-load retry after an actual API failure, keyboard-only editor operation, screen-reader output, largest text settings, dark theme, and performance profiling. The project has no `.unslop-anything/chart.md`; AMARA's visual direction was inferred from its existing brand assets and styles. Screenshots are in `/tmp/amara-unslop-pipeline-*-final.png` and are not committed.
