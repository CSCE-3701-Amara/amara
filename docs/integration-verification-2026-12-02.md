# Integration verification — December 2, 2026

Branch: `integration-and-debug`. Starting revision: `60c3b37`.
Scope: the merged AI assistance and hiring workflow changes from PRs #111 and
#112, including migrations, reviewer permissions, and existing regression suites.

## Findings and fixes

### AI repair migration bypassed the active schema

The full PostgreSQL test run failed while applying
`20261201000032_repair_assessment_ai_assistance.sql`: it referenced
`public.assessment_attempts`, which did not exist in the disposable database.
The integration helper deliberately creates an isolated schema and applies the
deployment migrations through its search path.

The repair migration now resolves tables through that same search path. This
preserves its default deployment behavior in `public` and prevents it from
modifying another schema during integration runs. A regression test applies
the full migration sequence and reapplies the repair twice, checking that the
consent constraint remains singular.

### AI review access did not follow question assignments

Human grading supports assignments per question, including an explicit manager
assignment that overrides an older assignment for the entire attempt. AI review
queries still checked only the older assignment. A database regression test
confirmed that an interviewer assigned to a question could not queue its AI
review.

AI enqueue and list queries now use question assignments first, with legacy
assignments as a fallback, and require an active interviewer in the owning
company. A combined feedback draft may contain suggestions from multiple
questions, so an interviewer must have access to every contributing source
question to read or edit it. Company managers retain access to their company's
drafts.

Regression assertions cover question-only assignment, filtered review lists,
denial of combined feedback for a partial reviewer, access for a reviewer with
all contributing questions, manager reassignment overriding legacy access, and
loss of access after interviewer deactivation.

### Concurrent Playwright runs shared artifact output

The first broad browser run completed 489 cases successfully, skipped its
opt-in real-backend case, and reported two artifact cleanup errors. Running the
unit suite concurrently had removed browser trace files because both configs
used the default output directory. These were runner failures rather than
failed application assertions; both affected autosave cases passed separately.

The unit config now writes to `tests/artifacts/unit`, outside the browser
suite's `test-results` directory. Both suites can retain independent artifacts.

### Real backend browser harness lacked required grader setup

The opt-in browser harness reached pipeline publication but could not publish
its open-ended assessment stages: the current rules require stage graders,
and the fixture had none. Its test router also lacked the company interviewer
listing needed by the editor. The harness now registers the real profile
handler, seeds an active interviewer, and selects that grader for each stage.
It also writes artifacts into its own temporary directory. The real workflow
then passed without bypassing publication validation.

## Additional AI browser coverage

`ai-review-integration.spec.ts` exercises the reviewer UI with controlled API
responses. It requests an AI review, displays its observations, and confirms
that human observations remain empty and final grading remains disabled.
It also edits candidate feedback and checks that disclosure occurs only after
the manager confirms the release dialog, with `aiGenerated: true` in the
request. This case passed independently.

## Verification evidence

- Full Go suite with `-count=1 -cover` and PostgreSQL 16: passed after fixes.
- AI reviewer regression, including assignment overrides: passed.
- Repair migration reapplication in an isolated schema: passed.
- Frontend unit suite: 29 passed; rerun with separate artifact output passed.
- ESLint, TypeScript, and Next.js production build under Node 24: passed.
- Go vet, staticcheck, gosec, and diff whitespace checks: passed.
- Both autosave browser cases affected by artifact cleanup: passed on rerun.
- Full clean browser rerun: 492 passed, one opt-in real-backend case skipped.
- Opt-in real-backend browser harness, executed separately: passed. It verified
  pipeline save/reload/publication, assessment worker release, candidate
  autosave/reload/submission, application version pinning, and admission to the
  new version for a later application.

## Reproducing the checks

Use a dedicated PostgreSQL 16 test instance and export its connection string
as `AMARA_TEST_DATABASE_URL`. The helper applies migrations to disposable
schemas; do not point verification commands at a production database.

```sh
go test -count=1 -cover ./...
go vet ./...
staticcheck ./...
make gosec

# Run from the root with Node 24 available on PATH for the nested browser run.
AMARA_BROWSER_E2E=1 go test ./internal/invw/adapters/http \
  -run '^TestBrowserPipelineAssessmentPostgres$' -count=1 -v

cd web
npm run test:unit
npm run test:e2e
npm run lint
npx tsc --noEmit
npm run build
```

Run the real-backend harness after the ordinary browser suite: both start
Next.js from the same checkout and need its development build directory.

## Limits

The shell did not have `GEMINI_API_KEY` or enabled AI assistance configuration.
Gemini transport tests therefore used controlled HTTP responses, covering
structured output, malformed/truncated output, error sanitization, and
retryability. This pass does not establish live Gemini availability, model
access, billing configuration, output quality, or deployed provider behavior.

Browser cases with intercepted API responses verify UI behavior and payloads.
The separate opt-in Go browser harness exercises Next.js, Chromium, real HTTP
handlers, real sessions, isolated PostgreSQL, and the assessment instance
worker together. Neither test style by itself establishes production load or
recovery targets.

## Runtime and schema audit follow-up

The running development database was compared with a fresh schema created from
the complete migration sequence. A first repair recovered platform objects
skipped when independently merged branches reused migration versions 21–23.
Another comparison identified nine missing legacy assessment-result columns,
five checks, and one index. Because the candidate results query references the
legacy table even when it has no matching rows, these missing columns cause a
query failure rather than an empty result.

`20261202000001_repair_candidate_assessment_results.sql` restores that result
schema additively. A regression test reproduces the query failure, reapplies
the repair twice, and confirms that the original assessment row remains pending
without an invented outcome or feedback. The development database now has all
703 expected columns and the five restored checks.

Judge0's private cgroup controllers are initialized before its server and worker
drop privileges to `judge0`. The pinned upstream scripts also printed exported
environment credentials through `tee`; the wrapper retains the environment
file while removing that output. After restart, both services had their expected
controllers and environment files, with no environment dumps or cgroup startup
errors. Synthetic Python, JavaScript, TypeScript, Go, and C++ submissions all
completed successfully; a further submission passed after the logging fix.

The standalone database integrity script was stale and referenced removed
`users`, `roles`, and tenant compatibility tables. It now checks the deployed
schema's application uniqueness, foreign keys, result/disclosure rules, report
validation, and private-table RLS settings. It passed against a fresh isolated
schema and is now included in backend CI. Frontend CI now invokes the separate
unit suite before browser tests.

Follow-up checks passed: the full PostgreSQL-backed Go suite, vet, staticcheck,
gosec, the schema integrity script, all 29 frontend unit tests, API readiness,
frontend API routing, and sandbox availability. The production frontend npm
audit and Go vulnerability scan reported no vulnerabilities. These observations
do not establish live Gemini or SMTP delivery behavior.
