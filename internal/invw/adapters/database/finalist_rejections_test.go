package database

import (
	"encoding/json"
	"errors"
	"testing"

	canddatabase "github.com/CSCE-3701-Amara/amara/internal/cand/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestFinalistRejectionPreservesReasonAndPublishesOnlyReviewedFeedbackPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const (
		candidate   = "00000000-0000-0000-0000-000000000101"
		company     = "00000000-0000-0000-0000-000000000110"
		posting     = "00000000-0000-0000-0000-000000000120"
		application = "00000000-0000-0000-0000-000000000130"
		unknown     = "00000000-0000-0000-0000-000000000199"
		reason      = "Internal hiring decision"
		summary     = "Reviewed candidate feedback"
	)
	if _, err := pool.Exec(ctx, `
		INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ('00000000-0000-0000-0000-000000000101', 'Candidate', 'candidate@example.test', '', '', now());
		INSERT INTO companies (id, email, password_hash, salt, legal_name)
		VALUES ('00000000-0000-0000-0000-000000000110', 'company@example.test', '', '', 'Example Labs');
		INSERT INTO job_postings (id, company_id, title)
		VALUES ('00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000110', 'Engineer');
		INSERT INTO applications (id, posting_id, cand_id, status)
		VALUES ('00000000-0000-0000-0000-000000000130', '00000000-0000-0000-0000-000000000120', '00000000-0000-0000-0000-000000000101', 'finalist');
	`); err != nil {
		t.Fatal(err)
	}
	pipeline, err := NewPipelineRepository(pool).Create(ctx, company, posting)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		WITH published AS (
			UPDATE pipeline_versions SET is_published = true WHERE id = $2::uuid RETURNING id
		), execution AS (
			INSERT INTO pipeline_executions (id, application_id, pipeline_version_id, status, completed_at)
			SELECT gen_random_uuid(), $1::uuid, id, 'completed', now() FROM published RETURNING id
		), stages AS (
			INSERT INTO pipeline_stages (id, version_id, name, module_type, stage_order)
			SELECT gen_random_uuid(), published.id, 'Stage ' || n, 'assessment', n
			FROM published CROSS JOIN generate_series(1, 2) AS n RETURNING id
		)
		INSERT INTO stage_executions (id, pipeline_execution_id, stage_id, status)
		SELECT gen_random_uuid(), execution.id, stages.id, 'passed' FROM execution CROSS JOIN stages
	`, application, pipeline.VersionID); err != nil {
		t.Fatal(err)
	}
	offers := NewOfferRepository(pool)
	tracking := canddatabase.NewApplicationTrackingRepository(pool)
	if _, err := offers.RejectFinalists(ctx, unknown, "", []string{application}, reason); !errors.Is(err, ErrFinalistRejectionNotFound) {
		t.Fatalf("foreign company rejection: %v", err)
	}
	if _, err := offers.RejectFinalists(ctx, company, posting, []string{application, unknown}, reason); !errors.Is(err, ErrFinalistRejectionConflict) {
		t.Fatalf("stale batch rejection: %v", err)
	}
	if detail, err := tracking.Get(ctx, candidate, application); err != nil || detail.Status != "finalist" {
		t.Fatalf("application after invalid batch: %+v, %v", detail, err)
	}
	items, err := offers.RejectFinalists(ctx, company, "", []string{application}, reason)
	if err != nil || len(items) != 1 || items[0].Status != "rejected" || !items[0].Closed || items[0].FinalDecision || items[0].PipelineExecutionID == "" {
		t.Fatalf("finalist rejection: %+v, %v", items, err)
	}
	executionID := items[0].PipelineExecutionID
	if detail, err := tracking.Get(ctx, candidate, application); err != nil || detail.Status != "rejected" ||
		detail.FinalDecision == nil || *detail.FinalDecision || detail.FinalFeedback != nil || detail.RejectionFeedback != nil {
		t.Fatalf("candidate projection before release: %+v, %v", detail, err)
	}
	if _, err := pool.Exec(ctx, `
		WITH republished AS (
			INSERT INTO pipeline_versions (id, pipeline_id, version_number)
			SELECT gen_random_uuid(), pipeline_id, version_number + 1 FROM pipeline_versions WHERE id = $1::uuid
			RETURNING id, pipeline_id
		)
		UPDATE pipelines p SET published_version_id = republished.id
		FROM republished WHERE p.id = republished.pipeline_id
	`, pipeline.VersionID); err != nil {
		t.Fatal(err)
	}
	page, err := offers.ListFinalists(ctx, company, posting, 20, 0, true)
	var rejectedPage struct {
		Data []struct {
			RejectionExecutionID string `json:"rejectionExecutionId"`
		}
	}
	if err != nil || json.Unmarshal(page, &rejectedPage) != nil || len(rejectedPage.Data) != 1 ||
		rejectedPage.Data[0].RejectionExecutionID != executionID {
		t.Fatalf("historical rejection list: %s, %v", page, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE pipelines SET published_version_id = $1::uuid", pipeline.VersionID); err != nil {
		t.Fatal(err)
	}
	feedback := NewAssessmentRepository(pool)
	rawDashboard, err := feedback.PipelineDashboard(ctx, posting, company)
	var dashboard struct {
		Stages []struct {
			Candidates []struct {
				RejectionExecutionID *string `json:"rejectionExecutionId"`
			} `json:"candidates"`
		} `json:"stages"`
	}
	if err != nil || json.Unmarshal(rawDashboard, &dashboard) != nil ||
		len(dashboard.Stages) != 2 || len(dashboard.Stages[0].Candidates) != 1 || len(dashboard.Stages[1].Candidates) != 1 ||
		dashboard.Stages[0].Candidates[0].RejectionExecutionID != nil ||
		dashboard.Stages[1].Candidates[0].RejectionExecutionID == nil ||
		*dashboard.Stages[1].Candidates[0].RejectionExecutionID != executionID {
		t.Fatalf("persisted dashboard link after rejection: %s, %v", rawDashboard, err)
	}
	draft := summary
	saved, err := feedback.RejectionFeedback(ctx, company, executionID, &draft, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := feedback.RejectionFeedback(ctx, company, executionID, nil, &saved.Revision); err != nil {
		t.Fatal(err)
	}
	detail, err := tracking.Get(ctx, candidate, application)
	var published struct {
		Summary string `json:"summary"`
	}
	if err != nil || json.Unmarshal(detail.RejectionFeedback, &published) != nil || published.Summary != summary {
		t.Fatalf("candidate projection after release: %+v, %v", detail, err)
	}
	var internalReason string
	if err := pool.QueryRow(ctx, `SELECT finalist_rejection_reason FROM pipeline_executions WHERE id = $1`, executionID).Scan(&internalReason); err != nil || internalReason != reason {
		t.Fatalf("internal reason after release: %q, %v", internalReason, err)
	}
}
