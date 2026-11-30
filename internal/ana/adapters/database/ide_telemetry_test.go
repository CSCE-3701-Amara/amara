package database

import (
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestIDETelemetryLifecyclePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	var candidate, attempt string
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
			SELECT gen_random_uuid(), application.id, version.id FROM application, version RETURNING id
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
		FROM candidate, instance, stage_execution RETURNING candidate_id::text, id::text
	`).Scan(&candidate, &attempt)
	if err != nil {
		t.Fatal(err)
	}
	other := "00000000-0000-4000-8000-000000000001"
	events := []domain.IDEEvent{{
		ID: "00000000-0000-4000-8000-000000000002", Kind: "keystroke", OccurredAt: time.Now(),
	}}
	repo := NewIDETelemetry(pool)
	if err := repo.Ingest(ctx, candidate, attempt, events); !errors.Is(err, ErrTelemetryUnavailable) {
		t.Fatalf("ingest without consent: %v", err)
	}
	if err := repo.SetConsent(ctx, other, attempt, true); !errors.Is(err, ErrTelemetryUnavailable) {
		t.Fatalf("consent for another candidate: %v", err)
	}
	if err := repo.SetConsent(ctx, candidate, attempt, true); err != nil {
		t.Fatal(err)
	}
	if consent, err := repo.Consent(ctx, candidate, attempt); err != nil || !consent {
		t.Fatalf("consent = %v, %v", consent, err)
	}
	if err := repo.Ingest(ctx, other, attempt, events); !errors.Is(err, ErrTelemetryUnavailable) {
		t.Fatalf("ingest for another candidate: %v", err)
	}
	for range 2 {
		if err := repo.Ingest(ctx, candidate, attempt, events); err != nil {
			t.Fatal(err)
		}
	}
	eventCount := func(want int) {
		t.Helper()
		var count int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM ana_ide_telemetry_events`).Scan(&count)
		if err != nil || count != want {
			t.Fatalf("event count = %d, %v, want %d", count, err, want)
		}
	}
	eventCount(1)
	if _, err := pool.Exec(ctx, `UPDATE ana_ide_telemetry_events SET received_at = now() - interval '8 days'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	eventCount(0)
	if err := repo.Ingest(ctx, candidate, attempt, events); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetConsent(ctx, candidate, attempt, false); err != nil {
		t.Fatal(err)
	}
	eventCount(0)
}
