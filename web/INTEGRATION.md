# Frontend integration

The Next.js application forwards same-origin `/v1` requests to the Go API. For development setup see the [frontend README](README.md) and [backend configuration](../README.md#configuration). The [OpenAPI reference](../docs/api/openapi.yaml) describes registered operations, including operations that require provider configuration.

## Workspace connections

| Workspace | Connected workflows |
|---|---|
| Public and accounts | Registration, activation, sign-in and MFA, password recovery, shared candidate profiles. Candidate social sign-in requires an enabled provider. |
| Candidate | Job feed and posting details, saved/followed collections, applications and pipeline progress, individual assessments and supported recording uploads, released results, interviews and offers, profiles and dynamic resumes. |
| Employer | Posting management, pipeline graph save and publication, assessment authoring, application screening views, grading and result release, interview management, finalists and offers, scorecards and PDF export. |
| Interviewer | Assigned grading, interview availability, interview outcomes and scorecards, notifications, and profile. |
| Administrator | Company registration decisions, account and entity management, reports, and mutable posting taxonomies. |

The comparison screen still references an unregistered aggregate endpoint. Anonymity policy can be configured through the company API. See [future directions](../docs/future-directions.md#complete-hiring-workflows) for the remaining work on these workflows.

## Verification

The ordinary Playwright suite controls API responses to verify frontend states and requests. The opt-in Go browser harness uses Chromium, the Next.js application, real HTTP handlers and sessions, PostgreSQL, and the assessment worker. See the [December 2 integration report](../docs/integration-verification-2026-12-02.md) for the exercised flows and provider limits.

The [November design inventory](design/COVERAGE.md) records the original Figma review and its evidence as of that audit.
