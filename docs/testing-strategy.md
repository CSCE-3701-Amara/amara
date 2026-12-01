# AMARA testing strategy and rationale

Recorded: December 1, 2026. This document explains the strategy used in the
repository review and test implementation pass, the reasoning behind it, and
the limits of the evidence collected. The [testing plan](testing-plan.md)
describes the broader verification work and release criteria. This account
does not imply that every activity in that plan has been executed.

## 1. What the strategy protects

AMARA combines identity and access management, job applications, assessments,
versioned hiring pipelines, interviews, offers, and analytical reports. A
failure can expose candidate information, assign a decision to the wrong
application, lose assessment progress, or repeatedly contact an external
provider. Testing therefore prioritizes business consequences and state
transitions alongside the visible user experience.

The review used the functional requirements in `srs/05-functional/`, the use
cases in `srs/04-use-cases.md`, the quality targets in `srs/06-nfr.md`, the risk
register in `srs/08-risk-fmea.md`, and the API contract in `api/openapi.yaml`.
These sources establish expected behavior; reading the code identifies where
that behavior can fail and which test layer can observe it efficiently.

Accepted scope decisions also constrain the test oracle: admin controls use
the agreed bounded inventory, missed assessments retain automatic rejection,
and active applications remain pinned to their published pipeline version.
AI feedback was excluded from this pass at the user's request. Open SRS
questions remain in `srs/TBD.md` rather than becoming invented expectations.

## 2. Build on the existing tests

The first step was to inspect existing suites, their fixtures, and CI. We added
focused cases where risk justified more evidence, rather than creating a new
test framework or duplicating all existing scenarios.

| Layer | Repository location | What it can establish | Why it fits AMARA |
|---|---|---|---|
| Go domain and application tests | `internal/**/**/*_test.go` | Validation, normalization, state rules, and service decisions | Business rules can be exercised quickly with precise inputs |
| HTTP adapter tests | Tests beside Go HTTP handlers | Request validation, response behavior, authentication context, and provider boundaries | Access and protocol errors occur at these boundaries |
| PostgreSQL integration tests | Database adapter tests using `internal/testutil` | Migrations, SQL behavior, persisted transitions, and database constraints | PostgreSQL is part of the implementation contract |
| Frontend unit tests | `web/tests/unit/` | Pure transformations and helper behavior | Response mapping and graph logic can be checked without navigation |
| Browser tests | `web/tests/browser/` | User interactions, accessible controls, errors, and responsive layouts | Correct backend behavior must remain usable through the interface |
| Static checks and builds | `.github/workflows/` | Type errors, formatting, suspicious code, dependency findings, and build failures | These catch classes of problems outside behavioral assertions |

Most small decision cases belong near their owning package. Browser tests are
reserved for behavior that depends on rendering, navigation, focus, forms, or
browser APIs. Database behavior is checked against PostgreSQL rather than
assuming a mocked repository proves its queries work.

This arrangement keeps feedback fast while retaining deeper checks at the
boundaries where AMARA joins processes, storage, and external services.

## 3. White-box techniques used

White-box testing uses knowledge of implementation paths and internal state to
select meaningful cases. Assertions still target a business rule or observable
effect so harmless refactoring does not invalidate the test's purpose.

### Decision tables and state partitions

The assessment progress test exercises combinations that determine whether an
attempt can resume. The important question is whether an interrupted attempt
is still in progress; one successful example would not establish the behavior
of other states. OAuth callback tests likewise exercise both a valid linking
path and rejection when the browser session does not match the stored state.

### Boundary values and normalization

Posting tests cover validation boundaries, creation versus draft-save rules,
tag normalization, and legacy requirement mapping. Values near a rule's limit
are more useful than many arbitrary valid values because they distinguish
permitted and rejected inputs. Draft and creation rules are tested separately
because they intentionally allow different levels of completeness.

### Persistent state and terminal behavior

Retry tests inspect persisted status, attempt counts, scheduled delays, and
completion markers. A provider error alone does not establish that a worker
will recover or stop correctly. The tests call the worker again after terminal
failure to verify the completed item is no longer processed.

Interview booking permits an initial attempt plus three retries. Notification
email delivery uses three total attempts, with delays checked after the first
two failures. Keeping these policies explicit prevents the phrase "three
retries" from hiding an off-by-one assumption between subsystems.

## 4. Black-box techniques used

Black-box testing supplies inputs through an interface and checks its results.
It complements implementation inspection by exercising behavior from the
perspective of a caller or user.

The existing Playwright suite covers role journeys, forms, lifecycle dialogs,
assessment interactions, session entry, and recovery states. Responsive cases
exercise desktop, intermediate, and mobile widths. Role and label selectors
connect assertions to controls users can identify, making failures more useful
than selectors tied only to DOM structure.

Negative scenarios matter as much as success: a failed profile save must retain
edited values; a failed approval must permit a retry; a crafted dialog URL must
not authorize a mutation; and an integrity gate must produce an actionable
message before an evaluation report can be downloaded.

Many browser cases intercept API requests. They establish UI behavior under a
specified response and can assert outgoing payloads. They do not establish that
the live API, its database, OAuth configuration, or email provider behaves the
same way. Backend tests provide additional evidence, and a deployed integrated
journey remains a separate verification activity.

## 5. Deterministic dependencies and realistic storage

Provider fakes make success, rejection, and outage conditions reproducible
without real credentials, third-party availability, or delivery to real users.
OAuth provider tests use local HTTP responses; notification tests inject a
mailer; interview tests inject scheduling behavior.

PostgreSQL tests use the migration-backed test helper and an explicitly set
`AMARA_TEST_DATABASE_URL`. The execution pass used PostgreSQL 16, matching the
backend CI service. A Go run without a database must not be interpreted as
database verification if the integration cases are skipped.

Retry tests advance eligible work by updating its due timestamp rather than
waiting through real backoff intervals. This keeps the tests short while
preserving checks on the scheduled delay and final state. It does not measure
worker throughput or real production queue latency.

The notification failure test also checks that a provider error containing a
private recipient address is replaced with a generic stored and returned
failure. That joins reliability evidence with a concrete privacy assertion.

## 6. Test generation and review

Three Luna agents at xhigh effort were assigned bounded subsystem work: auth
and job rules, interview workflow behavior, and notification operations. Their
output was reviewed alongside the existing suites and run through focused
checks before the broader pass.

Delegation helped cover independent domains concurrently. Its usefulness
depends on review: generated tests can repeat implementation assumptions,
omit required fixture fields, or assert obsolete behavior. Passing generated
tests alone is not evidence of complete requirement coverage.

The concrete additions are:

| Test file | Additional evidence |
|---|---|
| `internal/auth/adapters/http/oauth_callback_test.go` | Provider linking after state/session validation and rejection before exchange for a mismatched session |
| `internal/auth/adapters/http/oauth_provider_test.go` | Provider configuration, authorization URLs, code exchange, stable subjects, and unsafe callback rejection |
| `internal/cand/domain/assessment_progress_test.go` | Resume eligibility across attempt-state combinations |
| `internal/job/domain/posting_test.go` | Posting boundaries, draft versus creation requirements, and normalization |
| `internal/invw/adapters/database/interview_booking_test.go` | Bounded booking retries, terminal outcome, participant notices, and no further processing |
| `internal/notify/adapters/database/repository_test.go` | Delivery success, bounded retry delays, terminal failure, and provider-error redaction |

## 7. How failures were investigated

The full browser run produced 486 passes, one skip, and five failures. Each
failure was compared with the implementation and its API contract before any
product defect was inferred.

| Failed scenario | Cause established during triage | Test correction |
|---|---|---|
| Qualitative grading | Missing `stageGraders` and obsolete assignment controls/endpoint | Supply stage graders and use the question-specific assignment route and current labels |
| Registration approval | Required verification evidence was absent from the scenario | Fill registry reference and requester identity evidence before approval |
| Company profile failure | A generic alert selector matched several legitimate alerts | Select the alert containing the profile failure message |
| Evaluation PDF gate | The intercepted URL omitted the requested `format=pdf` query | Match the actual PDF request |
| Feed search | The test expected `title` while keyword search submits supported `q` | Assert the keyword parameter while retaining pagination/filter checks |

These corrections preserve the business assertions. They do not suppress
errors by removing the workflow or broadly accepting any response. All five
originally failing cases subsequently passed in targeted reruns. The full
492-case suite was not rerun after those corrections.

This investigation demonstrates why failures need an explanation: a stale
fixture can crash a mocked page, and an unmatched route can return a fallback
response. Neither observation alone proves a production failure.

## 8. Verification record and repeatable commands

The execution pass completed `go test -cover ./...` with PostgreSQL 16,
frontend lint, TypeScript checking, and `git diff --check` successfully. The
browser results and targeted reruns are recorded above. This document does
not report a numerical coverage threshold or claim every branch was covered.

Typical local commands, from the repository root:

```sh
# Set this to a dedicated disposable PostgreSQL test instance first.
export AMARA_TEST_DATABASE_URL='postgresql://USER@HOST:PORT/DATABASE?sslmode=disable'
go test -cover ./...
go vet ./...
git diff --check

cd web
npm ci
npx playwright install chromium
npm run test:unit
npm run test:e2e
npm run lint
npx tsc --noEmit
npm run build
```

These commands describe the repeatable workflow; their presence is not a claim
that every command was run in this pass. Local frontend checks used Node 22;
frontend CI configures Node 24. CI also runs the production build. Backend CI
builds packages, applies migrations, and runs formatting, vet, staticcheck,
gosec, Semgrep, and govulncheck. Frontend CI currently invokes the browser suite
but does not explicitly invoke the separate `test:unit` script.

## 9. Defect reporting and evidence limits

No critical or high product defect was confirmed by this pass. Consequently,
no Jira issue was created. The Atlassian connector was also unavailable for
issue creation because it was not installed in the workspace.

A future confirmed finding should include the affected requirement, impact,
environment, reproduction steps, expected and actual results, and a failing
test or trace. Search Jira for duplicates before creating the issue. A missing
specification or an unexecuted test is a coverage gap and should be tracked as
such, with an owner and verification task.

The wider plan still calls for requirement-by-requirement traceability,
performance measurement, manual accessibility checks, recovery drills, and
configured staging provider journeys. Race detection, fuzzing, mutation testing,
and sustained concurrency tests can strengthen critical rules, but are not
claimed as completed here. The retained skip also needs explicit disposition
before using the suite as a release gate.

## 10. Why the strategy is effective

The strategy combines complementary observations: domain tests isolate rules,
HTTP tests exercise caller boundaries, PostgreSQL tests check real persistence,
and browser tests exercise user actions. A mistake missed by one layer can be
observed by another without moving every case into an expensive browser test.

Its efficiency comes from risk selection and controlled dependencies. Boundary
and state cases concentrate on where decisions change; injected failures make
rare outages repeatable; terminal-state assertions catch workers that would
otherwise continue acting indefinitely. Existing suites retain broad journey
coverage while focused additions deepen evidence around recent functionality.

Its credibility comes from keeping conclusions proportional to evidence. The
pass distinguishes successful checks, corrected test defects, skips, and work
that remains unexecuted. That makes the results useful for engineering decisions
without treating a green local run as proof of every production quality target.
