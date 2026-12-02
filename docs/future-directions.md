# Future directions

This roadmap records the most consequential gaps identified in the December 2, 2026 repository review. Priorities reflect how much each direction would improve or complete an existing workflow. The [current functional scope](srs/09-scope-feasibility.md) and [quality targets](srs/06-nfr.md) provide the baseline.

## Complete hiring workflows

| Direction | Current baseline | Completion milestone |
|---|---|---|
| Richer application intake and screening | The posting accepts a one-action application and screens against an optional years-of-experience minimum. | Add configurable required and optional questions, submission-time snapshots of answers and candidate evidence, and validated screening for education, language and location. Keep criteria stable once applications arrive and expose recorded reasons to authorized reviewers. Earlier FR-JOB-037 and withdrawn FR-JOB-040–042. |
| Finish policy controls and candidate comparison | The company pipeline policy API supports anonymity configuration. The UI displays individual scorecards and has a comparison screen, but its aggregate comparison API has no handler. | Expose safe policy editing in Pipeline Studio, including a preview of reveal-path validation. Complete a company-scoped comparison for up to four selected applications and verify masking before reveal across each result and export. Former FR-INVW-069 and browser portion of FR-INVW-070. |
| Complete candidate feedback | Managers can disclose scored results and author rejection summaries. Development AI can draft feedback from eligible, consented assessment responses. | Define reliable workflow-level generation for structured rejection feedback and supported stage policies. Include a summary, evidence-backed stage outcomes and next actions. Keep an explicit release decision and verify consent, redaction, stale-draft handling, and notification timing. Former FR-INVW-076 and FR-INVW-080–081. |

## Expand assessment and evaluation

| Direction | Current baseline | Completion milestone |
|---|---|---|
| Fairness and richer evaluation reports | ANA stores execution and pass-rate metrics, supports opt-in integrity review, and exports technical and available integrity evidence to PDF. | Validate scoring on representative data, define access and statistical rules for a demographic variance audit, and keep audit attributes out of candidate ranking. Evaluate behavioral evidence from team exercises or authorized review sources before adding a behavioral score or structured report export. Former FR-ANA-08 and the broader FR-ANA-10. |
| Shared assessment sessions | Assessment instances, timers, and responses belong to individuals. | Pilot timed pair or team exercises with grouping, shared workspace state, reconnect handling, and rubric evidence that can support meaningful individual assessment. Resolve no-show and identity-reveal rules before enabling the stage type. Former UC-INVW-012. |
| Candidate-facing AI collaboration | Development AI supports employer authoring and reviewer assistance. | Pilot a clearly disclosed LLM-paired coding module with scoped tools, a saved transcript, consistent timing and grading, and comparable assessment conditions. Former UC-INVW-013 and FR-INVW-092. |
| Integrity evidence across attempts | Consented paste and focus signals can flag individual submissions for manual review. | Evaluate cross-attempt similarity using representative data. Measure false positives and define data limits, access, retention, and reviewer disposition before use. Former UC-INVW-011. |

## Prepare for a supported deployment

- **Arabic and English workspaces.** Start with registration, application submission, assessment deadlines, and interview booking. Add a persisted language preference, Arabic RTL, localized messages and formatting, and keyboard and screen-reader checks in both languages. Preserve authored posting text and currency. Former UC-JOB-08 and FR-JOB-009–010.
- **Production operations and privacy.** Define the deployment region and repeatable infrastructure, ingress and TLS, worker scaling, alerts, backups and restore exercises. Test load and recovery against the SRS targets. Define data-access and erasure workflows and evaluate object storage for documents and videos, with authorization and retention throughout. See [operational and verification open items](srs/TBD.md).
- **Provider readiness.** Verify delivery, retry and recovery with configured SMTP, Calendar/Meet and Judge0. Establish data-processing requirements and evaluate output quality on a consented test set before expanding Gemini beyond development. The [December 2 verification report](integration-verification-2026-12-02.md#limits) records the evidence available at the time of review.

Other withdrawn ideas include bilateral ratings, preference-based job recommendations, saved searches, posting duplication, pre-application screening hints, and guaranteed sub-second IDE event delivery. The existing reporting, collection, authoring, and batched telemetry workflows provide a starting point if those ideas are prioritized.
