## 5.5 ANA: Candidate Analytics & Evaluation Subsystem

Owner: Ali Mohamed | Status: Final | Last updated: 2026-10-14 | Jira: AMARA-33

### 5.5.1 Scope

ANA records consented coding IDE interaction events, derives technical and integrity metrics, and produces a company-scoped candidate evaluation PDF. INVW owns grading and hiring decisions.

### 5.5.2 Functional requirements

| ID | Requirement | Use case |
|---|---|---|
| FR-ANA-01 | The browser records coding IDE interaction event kinds and timestamps for opted-in attempts and sends them in batches. Keystroke events contain no typed characters. | UC-ANA-001 |
| FR-ANA-02 | Paste events include the paste size in UTF-16 code units. | UC-ANA-001 |
| FR-ANA-03 | Focus-loss and focus-return events are associated with the authenticated candidate’s attempt. | UC-ANA-001 |
| FR-ANA-04 | Grading records the slowest measured test-case runtime when available. | UC-ANA-002 |
| FR-ANA-05 | Grading records the peak measured memory usage when available. | UC-ANA-002 |
| FR-ANA-06 | Grading records a static complexity estimate for each coding answer. | UC-ANA-002 |
| FR-ANA-07 | The technical scorecard records the unweighted pass percentage rounded to a whole number. A sandbox runtime crash sets this analytical score to zero and records the failure evidence. | UC-ANA-003 |
| FR-ANA-09 | With the integrity workflow enabled and consent given, the system derives a 0–100 risk score from paste sizes and qualifying focus-loss events. | UC-ANA-004 |
| FR-ANA-10 | A company Hiring Manager can download a PDF with available technical and integrity results from the application scorecard after submitted coding attempts are graded. The export respects the application’s identity-reveal state. | UC-ANA-005 |
| BR-ANA-11 | A score above 70 requires manual review before PDF export. It does not determine a hiring outcome. | UC-ANA-004, UC-ANA-005 |
| ERR-ANA-12 | The browser queues unsent events, restores them from browser storage when available, and retries while the coding workspace is open. | UC-ANA-001 |
| ERR-ANA-13 | Grading retains partial diagnostics, records case failure status, and represents missing measurements as unknown. | UC-ANA-002 |
| ERR-ANA-14 | PDF rendering failures are retried up to three times. A terminal failure appears on the application scorecard. | UC-ANA-005 |

See [assessment IDE telemetry](../../../README.md#assessment-ide-telemetry) for consent, scoring, and retention details.
