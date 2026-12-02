## ANA — Candidate Analytics & Evaluation

### Original logical design

![Figure 1. ANA components and dependencies](../img/03-epic-ANA.png)

Figure 1. ANA logical components and dependencies. [PlantUML source](../src/03-epic-ANA.puml).

The figure records the original design. The following responsibilities describe the current workflow.

### Components and responsibilities

| Component in source diagram | Responsibility in the modular monolith |
|---|---|
| Telemetry Ingestion Service | Validates batches of consented coding IDE events. |
| Execution Metrics Calculator | Calculates runtime, peak memory, and complexity approximation from sandbox results. |
| Pass Rate Scorer | Derives the technical pass-rate score from test outcomes. |
| Integrity Risk Evaluator | Produces the configured risk score/evidence and review flag; it does not by itself set INVW application status. |
| Candidate Report Generator | Produces a company-scoped PDF with available technical and integrity outputs. |

### Interactions and decisions

- The browser submits opted-in IDE events. The grading worker supplies sandbox outcomes.
- ANA produces ANA-owned metrics/reports and supplies a Candidate scorecard/report through `ICandidateScorecard`. INVW owns stage/offer/application outcomes; ANA cannot write those records.
- `IPipelineData` is a read-only access path for ANA. Analytics/report generation should run in workers when it exceeds request budgets.
- Telemetry is sensitive. Collection, processor sharing, prompt use, retention, access, and regional storage follow the privacy requirements in `docs/srs/06-nfr.md`.
- On sandbox/provider failure, the evaluator must preserve available diagnostics and represent the run as failed/pending according to the ANA workflow rather than fabricating a successful score.

### Architectural decision

ANA remains an analytical bounded module in the modular monolith for the initial release, but is read-only with respect to source-epic records. Report generation and high-volume telemetry can scale on worker replicas. If ANA's ingestion or compute profile later threatens transactional hiring paths, its stable input/output contracts provide a seam for independent scaling or extraction.

### Related SRS use cases

The ANA component source references telemetry ingestion, execution metrics, technical pass-rate, integrity evaluation, and report generation cases. See the consolidated [ANA use cases](../../srs/04-use-cases.md#46-ana-use-cases). ANA functional requirements are in [`docs/srs/05-functional/ana.md`](../../srs/05-functional/ana.md).
