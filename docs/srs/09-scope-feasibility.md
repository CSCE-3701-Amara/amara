## 9. Current scope and verification

The functional scope below reflects the December 2, 2026 checkout. The underlying evidence is the browser entry points, registered Go handlers, workers, and PostgreSQL migrations. See the [functional requirements](05-functional/) and [use cases](04-use-cases.md) for the behavior of each workflow.

| Area | Current scope |
|---|---|
| Accounts and trust | Registration and activation, password and MFA flows, configured Candidate social sign-in, manual administrator review of company requests, profiles, sharing, supporting documents, and scoped administration. |
| Postings and applications | Posting management, discovery, saved jobs, company following, application intake and minimum-experience screening. |
| Hiring | Versioned pipeline graphs, individual assessments including recordings, grading and decisions, identity-reveal policy, Google Calendar/Meet booking when configured, finalists, offers, and durable hiring notices. |
| Candidate records | Application tracking, released results and feedback, earned credentials, and a dynamic resume built from profile and credential data. |
| Analytics and AI | Opted-in IDE telemetry, technical scoring and execution metrics, integrity review, and evaluation PDFs. Configured Gemini assistance for authoring and response review is development-only. |

See the [December 2 integration verification](../integration-verification-2026-12-02.md) for the PostgreSQL, browser, and sandbox checks previously run. Provider operation depends on environment configuration. Load, recovery, and other production quality targets still require their own evidence.

Withdrawn and incomplete capabilities are tracked in [future directions](../future-directions.md). The [non-functional requirements](06-nfr.md) describe quality targets. The [open items register](TBD.md) tracks outstanding specifications and verification work.
