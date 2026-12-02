# DAG pipelines and code execution

[Pipeline Studio](pipeline-studio.md) describes draft graph storage, validation, publication, and version pinning. The execution worker releases root stages and waits for all incoming stages to pass before releasing a join.

Candidates can save answers and reopen active attempts with their saved responses. The authenticated attempt read includes the candidate’s saved source and language, with hidden test cases excluded.

For an editable coding attempt, `POST /v1/assessment-attempts/:attemptId/run` accepts the question ID, language, source, and optional stdin. The API checks ownership, attempt state, and deadline. The run returns execution output without saving the answer or grading it. Provider unavailability returns a service error and leaves assessment state intact.

The API uses Judge0 for candidate runs. The worker uses it for grading submitted answers against saved test-case snapshots. Configure both execution roles as described in the [backend README](../README.md#configuration). Assessment grading uses the published scoring configuration. ANA records a separate technical pass-rate scorecard.

See the [OpenAPI reference](api/openapi.yaml) for payloads and the [integration verification](integration-verification-2026-12-02.md#runtime-and-schema-audit-follow-up) for the sandbox checks.
