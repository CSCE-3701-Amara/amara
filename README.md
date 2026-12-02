# Amara

Amara's backend is a Go modular monolith using Gin. Business modules live under
`internal/`; shared HTTP, configuration, and logging code lives under
`internal/platform/`. See [backend module boundaries](internal/README.md).

## Run the API

Install Go 1.26.11 or newer, then run from the repository root:

```sh
go mod download
make run
```

The API defaults to `:8080`. Check liveness with:

```sh
curl http://localhost:8080/health
# {"status":"ok"}
```

The API connects to the Amara Supabase PostgreSQL instance at startup and
fails fast when the database is unreachable. `/health` reports process
liveness only. See [the Supabase ADR](docs/sdd/adr/0001-supabase-postgres.md)
for the connection and migration approach.

## Docker Compose

Compose builds the backend image (the API and worker are two execution roles
of one codebase) and the web client image. It also starts a local Judge0 demo
stack with its own PostgreSQL and Redis; Amara data stays in Supabase. The
Judge0 configuration uses local demo credentials and is not for production.

```sh
docker compose up --build
```

Host ports default to `API_PORT=8080` and `WEB_PORT=3000`; set them in the
shell environment when the defaults collide.

- API: `http://localhost:8080/health`
- Web: `http://localhost:3000` (Next.js server with standalone runtime, proxying `/v1` to the
  API, so browser traffic is same-origin)
- Worker: same image as the API

Secrets follow the single Infisical path used by the rest of the project: run
Compose under the Infisical CLI with the backend folder — database credentials
are required and Compose refuses to start without them:

```sh
infisical run --env=dev --path=/backend -- docker compose up
```

`docker-compose.yml` interpolates consuming variables from the injected
environment (for example `DATABASE_URL: ${DATABASE_URL}`); a local `.env` file
stays non-secret. Future provider integrations add their variables to the
same environment block.

For the Google Calendar/Meet and SMTP localhost walkthrough, including the
development OAuth callback and real booking checks, see
[Live interviews](docs/live-interviews.md#local-end-to-end-verification).

## AI assessment assistance (local demo)

AI assistance is disabled by default and only starts when `APP_ENV=development`.
It uses Gemini 3.8 Flash for behavioral question drafts, coding-question
recommendations, response-review suggestions, and complete pipeline graph
drafts. The pipeline editor’s “Create pipeline with AI” button creates and saves
an unpublished graph using the job listing and shared starter assessments.
Company modules, interviewers, and seniority overrides are optional. Review the
generated graph and assign any required human graders before publishing.

Apply `20261202000002_shared_assessment_catalog.sql` with the other migrations
before deploying the API and frontend. It exposes the 24 seeded coding problems
and 18 behavioral starters as shared, read-only assessment modules. Companies can
use these modules directly or copy them into their workspace; company-private
modules remain isolated. The shared catalog also supplies the coding problem library.

Google's unpaid Gemini tier may use submitted prompts and responses to improve
its products. Because this project requires a no-training processor, enable this
integration only with a Google AI Studio project that has billing activated so
the paid-service data terms apply. The explicit configuration confirmation
below is required before either the API or worker will start AI assistance.
Use synthetic candidate answers for local verification. The candidate response
review feature also requires each candidate to opt in before starting the
assessment.

Add these values to Infisical under `/backend` in the `dev` environment:

```text
AI_ASSISTANCE_ENABLED=true
AI_ASSISTANCE_MODE=demo
AI_ASSISTANCE_CONSENT_VERSION=gemini-paid-demo-v1
GEMINI_API_KEY=<key from the billing-enabled Google AI Studio project>
GEMINI_MODEL=gemini-3.5-flash-lite
GEMINI_PAID_DATA_PROCESSING_CONFIRMED=true
```

`GEMINI_MODELS_ENDPOINT` and `GEMINI_TIMEOUT` are optional; defaults are the
Google Gemini API endpoint and `45s`. Gemini 3 requests use low thinking for
interactive draft and review work. The HTTP write timeout must be at least five
seconds longer than the Gemini timeout; the Compose development default is
`55s`. Keep the key in Infisical and never commit it. Apply the
assessment-assistance migration before using these routes, then restart both
containers:

```sh
infisical run --env=dev --path=/backend -- docker compose up --build
```

The paid-data confirmation is an operator assertion that billing is enabled for
the project/key. The app keeps this feature local-only; production use needs a
separate privacy and processor review.

## Database migrations

Schema lives in `supabase/migrations/` and runs against the linked Supabase
project (`amara-dev`) with the Supabase CLI. Epic schemas are `accounts`,
`cand`, `job`, `invw`, and `ana` — the `auth` schema name is reserved by
Supabase. See [the ADR](docs/sdd/adr/0001-supabase-postgres.md).

```sh
supabase login                      # once per machine
infisical run --env=dev --path=/backend -- supabase db push
supabase migration new <name>       # create the next migration file
```

`supabase link` was already run for this checkout; new checkouts need
`supabase link --project-ref=<ref>` plus the database password. Do not apply
schema changes through the dashboard SQL editor; they must exist as migration
files in this repository. `supabase db push` applies to the linked remote
project, so confirm the link is the intended development project before
running it. The Infisical command supplies the `/backend` environment to the
Supabase CLI as well as the API. If the CLI asks for a database password, use
the password for that linked project.

## Infisical

Infisical is the secrets manager. The CLI injects configuration and secrets as
environment variables before starting the API; Go reads them once at startup.
The API does not load `.env` files or require Infisical credentials in its code.
See the official [CLI setup](https://infisical.com/docs/cli/usage) and
[runtime injection example](https://infisical.com/blog/secure-secrets-management-for-cursor-cloud-agents).

After installing the CLI, log in (select the US Region) and run the API.
The committed [.infisical.yaml](.infisical.yaml) links this checkout to the
Amara project, so `infisical init` is only needed when creating a new project:

```sh
infisical login
make run-secrets
```

All API configuration and secrets live in the `backend` folder of the
project's `dev` environment. The Makefile targets that folder by default;
select another environment with:

```sh
make run-secrets INFISICAL_ENV=staging
```

For CI and deployment, authenticate a machine identity outside the application,
provide its access token as `INFISICAL_TOKEN`, and pass the project explicitly:

```sh
make build
infisical run --projectId=YOUR_PROJECT_ID --env=prod --path=/backend -- ./bin/api
```

Use your actual project ID, environment slug, and folder. Set `APP_ENV=production`
in the production environment. No project ID or credentials are preconfigured.
Restart the API after changing injected values so it reads the new configuration.

## Candidate evaluation PDF

Hiring managers can download an evaluation PDF from the application scorecard
after submitted coding attempts have been scored. If an attempt exceeds the
integrity threshold, the review must be marked complete before export. The PDF
uses the anonymous candidate reference until the pipeline's identity reveal.
Behavioral scoring appears as unavailable until its separate data source ships.

The report routes require the analytics scorecard, execution, integrity, and
report notification migrations. If rendering fails, Amara retries up to three
times and posts an error on the application scorecard.

### Candidate sign-in and document OCR

Configure each candidate sign-in provider with its `_CLIENT_ID`,
`_CLIENT_SECRET`, and `_REDIRECT_URL` variables. Use the prefix
`GOOGLE_SIGNIN`, `GITHUB_OAUTH`, or `LINKEDIN_OAUTH`. Register the callback
on the browser-facing Amara origin at `/v1/auth/oauth/{provider}/callback`,
where the provider is `google`, `github`, or `linkedin`. Enable LinkedIn's
OpenID Connect sign-in product for the LinkedIn application. Candidates
connect their provider from their signed-in profile, and configured
authenticator MFA applies to later provider sign-ins.

Set `AMARA_BACKEND_BUILD_TARGET=api-with-ocr` in Docker Compose to enable
local OCR for the first three pages of scanned English PDFs. For a native
API deployment, install Poppler and Tesseract with English language data.
Profile suggestions require candidate review. Documents are kept until
the owner deletes the upload or the account is deleted.

## Configuration

[.env.example](.env.example) lists non-secret settings and development values.
Defaults apply when a variable is absent; invalid values fail startup.
An explicitly empty origin or proxy list disables that feature.

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_ENV` | `development` | `development`, `test`, `staging`, or `production` |
| `LOG_LEVEL` | `info` | Minimum slog level, such as `debug`, `info`, `warn`, or `error` |
| `HTTP_ADDR` | `:8080` | Listen host and port |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | Time allowed to read request headers |
| `HTTP_READ_TIMEOUT` | `15s` | Time allowed to read the whole request |
| `HTTP_WRITE_TIMEOUT` | `30s` (AI default: timeout + `5s`) | Response write deadline |
| `HTTP_IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | Time allowed to drain requests after SIGINT or SIGTERM |
| `GEMINI_TIMEOUT` | `45s` | Gemini request deadline, configurable from `1s` to `60s` |
| `CORS_ALLOWED_ORIGINS` | Local Vite origins in development | Comma-separated exact HTTP(S) origins; empty by default in other environments |
| `HTTP_TRUSTED_PROXIES` | Empty | Comma-separated trusted proxy IP addresses or CIDR ranges |
| `DATABASE_URL` | Required | PostgreSQL connection string; secrets arrive through Infisical. Use the Supavisor session pooler URL for local runs |
| `JUDGE0_URL` | Optional | Judge0 CE base URL. Set on the worker to enable automatic code grading |
| `JUDGE0_AUTH_TOKEN` | Optional | Native Judge0 `X-Auth-Token` credential. Inject through Infisical if the service requires authentication |
| `JUDGE0_LANGUAGE_IDS` | Optional | JSON map from saved language names to Judge0 language IDs. Defaults to JavaScript 63, TypeScript 74, Python 71, Go 60, and C++ (`cpp`) 54 |
| `JUDGE0_ALLOW_LOCAL_HTTP` | `false` | Set to `true` in development to allow unauthenticated HTTP to a loopback IP. Credentialed connections always require HTTPS |
| `AUTH_MFA_ENCRYPTION_KEY` | Required | Exactly 32-byte secret used to encrypt MFA secrets at rest |
| `DB_POOL_MAX_CONNS` | `4` | Connection pool ceiling per process; shared Supabase plans are small |

Apply the database migrations before enabling Judge0. Use a trusted Judge0 CE
instance with sandbox networking disabled and check the language IDs against
that instance's `GET /languages`. The worker grades submitted attempts from
their saved responses and test-case snapshots, including deadline submissions.
It sends candidate source and test inputs to Judge0 and compares stdout with
expected outputs in Amara. Comparison normalizes CRLF and ignores trailing
newlines. Blank answers earn zero passed cases. Provider errors leave the
attempt pending for retry, which reruns the attempt's cases.

The worker writes an ANA technical scorecard when it finalizes code grading.
The scorecard uses the unweighted percentage of passed test cases across the
attempt, rounded to the nearest whole percent. A sandbox runtime crash sets
that analytical score to 0% and records the question, test-case position, and
sandbox status for review. The scorecard adds no advancement or rejection rule.
Attempts graded before this migration receive a scorecard if later regraded.
The worker also stores the slowest measured case runtime, peak measured memory,
the static complexity estimate for each answer, and timeout or runtime status by
case. It preserves measurements from failed executions and represents missing
measurements as unknown. Source, inputs, and sandbox output are excluded from
analytics records.

For mixed attempts that require human scores, the company submits evidence for
all non-code questions to the assessment evaluation endpoint. The worker then
combines that evidence with Judge0 case counts and finalizes the attempt.

Development allows `http://localhost:5173` and `http://127.0.0.1:5173`.
Cookie credentials are disabled; cross-origin clients can send an `Authorization`
header. Configure trusted proxies explicitly when deploying behind a load balancer.

Logs use a compact, readable format by default in container consoles; set
`LOG_FORMAT=json` for structured JSON ingestion. Each request receives a
generated `X-Request-ID`, also available through `http.RequestID(ctx)` and in
JSON error responses. Request logs include
route templates, status, and duration; they omit bodies, headers, query strings,
and path parameter values. Gin prints its route diagnostics in development mode.

## Development commands

```sh
make build          # Build bin/api
make test           # Run Go tests
make vet            # Run go vet
make gosec          # Run gosec with the reviewed false-positive exceptions
make govulncheck    # Check Go code and both executables' dependency modules
make fmt            # Format Go packages
go test -race ./... # Check for data races
```

Business HTTP adapters register routes under `/v1` through the server's
`RouteRegistrar` functions. Construct their dependencies in `cmd/api/main.go`;
keep business logic and authentication policy in the owning module.

`POST /v1/auth/company-registrations` uses the shared database service and
the HIBP password compromise checker. Candidate/interviewer registration at
`POST /v1/auth/registrations` sends verification codes through the configured
SMTP server. Set `SMTP_HOST`, `SMTP_PORT`, and `SMTP_FROM`; authenticated
servers also require `SMTP_USERNAME` and `SMTP_PASSWORD`. Both endpoints use
the shared request ID, logging, recovery, and CORS middleware.

The worker also needs `WEB_APP_URL` to build trusted links in notification
emails. Local Compose defaults it to `http://localhost:3000`; staging and
production must set it to the public AMARA workspace URL using HTTPS.
The worker sends an AMARA-branded email when a requested AI response review
finishes and when a hiring manager releases an assessment result. Review emails
go to the company or assigned interviewer who requested them; candidate emails
are created only after the result is approved and released. Both events also
appear in the recipient's in-app notification list. Apply the assessment email
notification migration and keep the existing notification worker and SMTP
configuration enabled.

The `gosec` executable must be installed before running `make gosec`.
[.gosec.json](.gosec.json) excludes only G101 (hardcoded credentials) in the
generated `auth_registration.sql.go`, `login.sql.go`, and `mfa.sql.go` files:
the four flagged constants are parameterized SQL statements containing column
names such as `secret` and `password_hash`, with credential values supplied at
runtime. Other rules still scan these files, and G101 remains enabled elsewhere.
The configuration survives `sqlc generate` without editing generated code.
The SHA-1 exceptions are annotated at their exact import/call sites: HIBP uses
SHA-1 hash prefixes for breach lookups, and TOTP uses HMAC-SHA-1 for existing
authenticator enrollments. Password storage continues to use Argon2id.

Install `govulncheck` before running `make govulncheck`. It scans all Go packages,
then checks the API and worker dependency modules, rejecting advisories even
when the executables do not call the affected functions. CI uses the Go version
in `go.mod`, and Docker builds use Go 1.26.11.
The pinned `golang.org/x/crypto` revision removes the unmaintained OpenPGP
package, addressing [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) in
addition to the security fixes included in its preceding release.

CI runs Go vet, Staticcheck, gosec, govulncheck, and Semgrep (`p/default`) on
pull requests. To run the individual checks locally, install the required tools:

```sh
go install honnef.co/go/tools/cmd/staticcheck@latest
go install github.com/securego/gosec/v2/cmd/gosec@latest
go install golang.org/x/vuln/cmd/govulncheck@latest
uv tool install semgrep
make vet
staticcheck ./...
make gosec
make govulncheck
semgrep scan --config p/default --error --strict --metrics=off .
```

### Provision a system administrator

After applying the database migrations, run `go run ./cmd/provision-admin -email operator@example.com`
with `DATABASE_URL` set for the intended environment and the administrator password supplied on
standard input by your secret manager. The command creates an administrator account and prints its ID.
Sign in through `POST /v1/auth/sessions` with the administrator email and password, then submit the
same credentials with the MFA code delivered to that email.

## Assessment IDE telemetry

Candidates can opt in separately for each active coding attempt. The service
accepts only event timestamps, event kinds, and paste sizes. Paste sizes are
measured in UTF-16 code units and capped at 65,536. It associates
events with the authenticated candidate's attempt. The browser retains pending
events in memory during a connection interruption and retries while the
workspace is open. Disabling telemetry deletes stored events for that attempt.

Raw events expire seven days after receipt. The worker sweeps expired data
hourly and removes expired consent records. Raw events are available to the
backend and have no employer-facing endpoint. Apply the telemetry migration
before deploying its API and worker.

The integrity score awards 10 points per 250 pasted UTF-16 code units, capped
at 60. A focus loss of at least five seconds adds 10 points if a qualifying
paste follows within 30 seconds after focus returns, capped at 40. At most
one focus bonus applies to each absence. Scores above 70 require manual
review and attach paste sizes and corroborating focus-loss timestamps. The
score is a review signal and does not change an application's hiring status.

With the integrity review workflow enabled, candidates see a new notice and
must opt in before their interactions are evaluated. Company reviewers see
only submitted attempts that belong to their company and exceed the review
threshold. Raw events and derived review evidence expire within the same
seven-day window. Withdrawing consent deletes both.
