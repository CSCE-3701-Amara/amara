package database

import (
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestEvaluationReportScopePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	var integrityAvailable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('ana_integrity_reviews') IS NOT NULL`).Scan(&integrityAvailable); err != nil {
		t.Fatal(err)
	}
	if !integrityAvailable {
		t.Skip("requires the AMARA-1288 integrity workflow migrations")
	}
	var candidate, attempt, company, application, anonymous string
	err := pool.QueryRow(ctx, `
		WITH candidate AS (
			INSERT INTO candidates(id, name, email, password_hash, salt, created_at)
			VALUES (gen_random_uuid(), 'Candidate', 'candidate@example.test', '', '', now()) RETURNING id
		), company AS (
			INSERT INTO companies(id, email, password_hash, salt, legal_name)
			VALUES (gen_random_uuid(), 'company@example.test', '', '', 'Company') RETURNING id
		), posting AS (
			INSERT INTO job_postings(id, company_id, title) SELECT gen_random_uuid(), id, 'Role' FROM company RETURNING id
		), application AS (
			INSERT INTO applications(id, posting_id, cand_id, status, screened_out)
			SELECT gen_random_uuid(), posting.id, candidate.id, 'admitted', false FROM posting, candidate RETURNING id
		), pipeline AS (
			INSERT INTO pipelines(id, posting_id) SELECT gen_random_uuid(), id FROM posting RETURNING id
		), version AS (
			INSERT INTO pipeline_versions(id, pipeline_id, version_number)
			SELECT gen_random_uuid(), id, 1 FROM pipeline RETURNING id
		), stage AS (
			INSERT INTO pipeline_stages(id, version_id, name, module_type, stage_order, advancement_rule)
			SELECT gen_random_uuid(), id, 'Code', 'assessment', 1, 'completion' FROM version RETURNING id
		), execution AS (
			INSERT INTO pipeline_executions(id, application_id, pipeline_version_id)
			SELECT gen_random_uuid(), application.id, version.id FROM application, version RETURNING id, anonymous_identifier
		), stage_execution AS (
			INSERT INTO stage_executions(id, pipeline_execution_id, stage_id, status)
			SELECT gen_random_uuid(), execution.id, stage.id, 'in_progress' FROM execution, stage RETURNING id
		), instance AS (
			INSERT INTO assessment_instances(id, application_id, stage_id, status, deadline)
			SELECT gen_random_uuid(), application.id, stage.id, 'in_progress', now() + interval '1 hour'
			FROM application, stage RETURNING id
		)
		INSERT INTO assessment_attempts(id, stage_execution_id, candidate_id, instance_id, status, started_at, deadline, selected_content, configuration_snapshot)
		SELECT gen_random_uuid(), stage_execution.id, candidate.id, instance.id, 'in_progress', now(),
			now() + interval '1 hour', '[{"questions":[{"format":"code"}]}]', '{}'
		FROM candidate, instance, stage_execution RETURNING candidate_id::text, id::text, (SELECT id::text FROM company), (SELECT id::text FROM application), (SELECT anonymous_identifier::text FROM execution)
	`).Scan(&candidate, &attempt, &company, &application, &anonymous)
	if err != nil {
		t.Fatal(err)
	}

	runSQL := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	runSQL(`UPDATE assessment_attempts SET submitted_at = now() WHERE id = $1::uuid`, attempt)
	repo := NewEvaluationReportRepository(pool)
	other := "00000000-0000-4000-8000-000000000001"
	if _, err := repo.Load(ctx, other, application); !errors.Is(err, domain.ErrReportNotFound) {
		t.Fatalf("report for another company: %v", err)
	}
	if _, err := repo.Load(ctx, company, application); !errors.Is(err, domain.ErrReportMetricsPending) {
		t.Fatalf("report before grading: %v", err)
	}
	runSQL(`INSERT INTO ana_technical_scorecards
        (attempt_id, passed_cases, total_cases, pass_rate_score, runtime_failures)
        VALUES ($1::uuid, 3, 4, 75, '[]')`, attempt)
	runSQL(`INSERT INTO ana_assessment_execution_metrics
        (attempt_id, slowest_runtime_ms, peak_memory_bytes, questions)
        VALUES ($1::uuid, 24, 4096, '[{"complexityEstimate":"O(n)","cases":[]}]')`, attempt)
	report, err := repo.Load(ctx, company, application)
	if err != nil || report.IdentityRevealed || report.CandidateReference != anonymous || len(report.Attempts) != 1 ||
		report.Attempts[0].PassRateScore != 75 || report.Attempts[0].IntegrityScore != nil {
		t.Fatalf("report before reveal and without consent: %+v, %v", report, err)
	}
	runSQL(`INSERT INTO ana_ide_telemetry_consent (attempt_id, notice_version, integrity_pending)
        VALUES ($1::uuid, 2, true)`, attempt)
	if _, err := repo.Load(ctx, company, application); !errors.Is(err, domain.ErrReportMetricsPending) {
		t.Fatalf("report while integrity pending: %v", err)
	}
	runSQL(`UPDATE ana_ide_telemetry_consent SET integrity_pending = false WHERE attempt_id = $1::uuid`, attempt)
	runSQL(`INSERT INTO ana_integrity_reviews (attempt_id, score, evidence, expires_at)
        VALUES ($1::uuid, 80, '[]', now() + interval '1 day')`, attempt)
	if _, err := repo.Load(ctx, company, application); !errors.Is(err, domain.ErrReportIntegrityReview) {
		t.Fatalf("report before required integrity review: %v", err)
	}
	runSQL(`UPDATE ana_integrity_reviews SET reviewed_at = now() WHERE attempt_id = $1::uuid`, attempt)
	runSQL(`INSERT INTO identity_reveal_records (id, candidate_id, application_id, revealed_by)
        VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3::uuid)`, candidate, application, company)
	report, err = repo.Load(ctx, company, application)
	if err != nil || !report.IdentityRevealed || report.CandidateReference != candidate || len(report.Attempts) != 1 ||
		report.Attempts[0].IntegrityScore == nil || *report.Attempts[0].IntegrityScore != 80 {
		t.Fatalf("report after review and reveal: %+v, %v", report, err)
	}
	if err := repo.QueueFailure(ctx, other, application); !errors.Is(err, domain.ErrReportNotFound) {
		t.Fatalf("queue failure for another company: %v", err)
	}
	if err := repo.QueueFailure(ctx, company, application); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FailureAt(ctx, other, application); !errors.Is(err, domain.ErrReportNotFound) {
		t.Fatalf("read another company's notification: %v", err)
	}
	if failure, err := repo.FailureAt(ctx, company, application); err != nil || failure == nil {
		t.Fatalf("owner's notification: %v, %v", failure, err)
	}
	if err := repo.ClearFailure(ctx, company, application); err != nil {
		t.Fatal(err)
	}
	if failure, err := repo.FailureAt(ctx, company, application); err != nil || failure != nil {
		t.Fatalf("cleared notification: %v, %v", failure, err)
	}
}
