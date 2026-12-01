# AMARA testing plan

Status: active plan. Requirements live in `docs/srs/05-functional/`, use cases in
`docs/srs/04-use-cases.md`, quality targets in `docs/srs/06-nfr.md`, and risks in
`docs/srs/08-risk-fmea.md`. This plan supplements the draft
[`conventions/testing.md`](conventions/testing.md). It does not resolve product
questions recorded in [`srs/TBD.md`](srs/TBD.md).

## Existing baseline

- Go unit, HTTP-adapter, and PostgreSQL integration tests are colocated under
  `cmd/` and `internal/`. CI builds the Go packages, applies migrations to
  PostgreSQL 16, runs `go test -cover ./...`, `go vet`, formatting, staticcheck,
  gosec, Semgrep, and govulncheck.
- Playwright unit tests live in `web/tests/unit/`; browser flows live in
  `web/tests/browser/`. Frontend CI runs E2E, ESLint, TypeScript, and a Next.js
  production build.
- Existing provider tests use local HTTP/SMTP fakes. Browser tests with mocked
  responses prove UI behavior, not live API/provider integration.
- `tests/database/schema_integrity.sql` and migration tests provide a base for
  schema checks. The current tests apply migrations in test schemas.

## Coverage strategy

Keep a requirement-to-evidence matrix in pull requests and test names. Map each
scenario to requirement/use-case IDs, risk, test layer, result, and owner. A
requirement without an automated or recorded manual check remains uncovered.
Prioritize authorization, privacy, irreversible transitions, concurrency, and
external-provider failures before visual polish.

| Area | White-box coverage | Black-box coverage | Requirement anchors |
|---|---|---|---|
| AUTH and privacy | Credential/MFA/session state tables; account lifecycle; OAuth state/PKCE and identity-link conflicts; repository ownership and deletion assertions; fuzz token and input parsers | Register, activate, log in/out, MFA, password reset, social-link, report, and admin flows; role and cross-company denial; cookie/origin/callback behavior | `auth.md`, UC-AUTH, privacy NFRs, account and identity FMEA risks |
| JOB and CAND | Screening rules, idempotency, date boundaries, capacity locking, feed filtering, saved response precedence, upload limits and retention | Posting creation/preview/publish, application submit/retry/withdraw, candidate profile, feed filters, sharing/anonymous identity and video response journeys | `job.md`, `cand.md`, UC-JOB/UC-CAND, application reliability NFRs |
| INVW pipeline and hiring | Graph invariants and fuzzing; version immutability and pinned applications; transaction rollback, lock ordering, competing decisions, grading evidence and deadline sweeps | Publish/preview, stage progression, assigned grading, missed/absent outcomes, interview booking/reschedule, finalist, offer response/expiry/withdrawal, notification inbox | `invw.md`, DAG spec, live interview and notification docs, UC-INVW-010 |
| ANA | Aggregation boundaries, scope filters, integrity signals, report generation and redaction; repository projection tests | Dashboard/report access, exports, company isolation, integrity review and failure presentation | `ana.md`, privacy/fairness/performance NFRs |
| Web and accessibility | Pure component/helper tests for response mapping, graph edits, route selection and error handling | Playwright role journeys at desktop/mobile sizes; keyboard-only workflows; axe scans; loading, empty, error, retry and expiry states | Frontend sitemap, `NFR-ACC-*`, UI use cases |
| Integrations and operations | Fake transports for retries, timeout budgets, idempotency keys, encryption, SMTP failure and cleanup | Staging smoke tests only with explicitly configured non-production providers; deploy/restore/health checks | `TBD-004`, `TBD-020` through `TBD-024`, reliability NFRs |

Use decision tables for authorization and lifecycle rules, boundary/value
partitioning for limits and time windows, property/fuzz testing for graph and
parser invariants, and concurrency tests for uniqueness, capacity, and
state-transition races. Use mutation testing selectively on critical rules
such as company scope, MFA enforcement, deadline handling, scoring, and
idempotency. Do not rely on line coverage as a substitute for behavior
coverage.

## NFR verification

- Measure NFR-PERF-001 through NFR-PERF-008 and NFR-PERF-013 under documented
  T1 concurrency; retain raw results and environment details. Include API
  p95/p99, application acknowledgement, search, screening, notification
  attempt, dashboard aggregation, route bundle, and 50-stage canvas targets.
- Run automated accessibility scans for NFR-ACC-001 routes and record manual
  keyboard plus screen-reader checks for NFR-ACC-010. Track WCAG 2.2 AA
  findings separately from automated checks.
- Exercise retry, provider outage, queue delay, and duplicate-request cases for
  NFR-REL requirements. Run scheduled database/object-store restore drills and
  record achieved RPO/RTO. Do not use production data in test fixtures.
- Keep security scans and dependency checks in CI; add explicit tests for
  secret redaction, upload authorization, company isolation, session cookie
  flags, and denial paths around privileged operations.

## Execution and defect handling

1. Generate subsystem test cases with Luna agents, review for overlap against
   the existing suite, then add cases beside their owning package or under the
   existing Playwright directories.
2. Run focused package/browser checks during development, followed by the CI
   commands. PostgreSQL tests use isolated PostgreSQL 16 databases and apply
   the complete migration sequence. Provider fakes are the default; live tests
   require an explicitly identified non-production environment and test
   accounts.
3. Record failures with exact test, environment, and reproduction evidence.
   Search Jira for duplicates before filing. File confirmed critical/high bugs
   with requirement/risk IDs, impact, expected/actual result, steps, logs or
   trace, and a suggested severity. Never create tickets from speculative
   gaps or mocked-only behavior.
4. Treat unresolved SRS decisions as traceability gaps, not implementation
   failures. Refer unresolved scope to `docs/srs/TBD.md`, including TBD-021
   functional/integration coverage and TBD-022 through TBD-025 quality
   evidence.

## Exit criteria

- Critical/high-risk requirements have a test or recorded manual verification
  and linked evidence.
- Go/PostgreSQL, web, static-analysis, contract, and migration checks pass in
  CI; flaky tests are fixed or quarantined with an owner and expiry.
- NFR performance, accessibility, and recovery evidence is attached to the
  milestone; remaining gaps have an owner and are not described as verified.
- Confirmed critical/high defects are filed or linked to an existing Jira issue.
