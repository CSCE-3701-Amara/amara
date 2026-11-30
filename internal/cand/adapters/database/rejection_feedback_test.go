package database

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	invwdb "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCandidateRejectionFeedbackReleasePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const executionID = "00000000-0000-0000-0000-000000000140"
	if _, err := pool.Exec(ctx, candidateFeatureFixture+`
		INSERT INTO pipelines (id, posting_id, rejection_feedback_mode)
		VALUES (md5('pipeline')::uuid, '00000000-0000-0000-0000-000000000120', 'human');
		INSERT INTO pipeline_versions (id, version_number, pipeline_id)
		VALUES (md5('version')::uuid, 1, md5('pipeline')::uuid);
		INSERT INTO pipeline_executions (id, application_id, pipeline_version_id, status)
		VALUES ('00000000-0000-0000-0000-000000000140', '00000000-0000-0000-0000-000000000130',
		        md5('version')::uuid, 'rejected');
	`); err != nil {
		t.Fatal(err)
	}
	review := invwdb.NewAssessmentRepository(pool)
	tracking := NewApplicationTrackingRepository(pool)
	draft := "Add more detail about your design decisions."
	if _, err := review.RejectionFeedback(ctx, featureOther, executionID, &draft, nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross-company draft save: %v", err)
	}
	empty, err := review.RejectionFeedback(ctx, featureCompany, executionID, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := review.RejectionFeedback(ctx, featureCompany, executionID, nil, &empty.Revision); !errors.Is(err, invwdb.ErrAssessmentConflict) {
		t.Fatalf("release without a draft: %v", err)
	}
	saved, err := review.RejectionFeedback(ctx, featureCompany, executionID, &draft, nil)
	if err != nil || saved.Feedback == nil || *saved.Feedback != draft || saved.AIGenerated || saved.ApprovedAt != nil || saved.ReleasedAt != nil {
		t.Fatalf("save human draft = %+v, %v", saved, err)
	}
	detail, err := tracking.Get(ctx, featureCandidate, featureApplication)
	if err != nil || len(detail.RejectionFeedback) != 0 {
		t.Fatalf("candidate saw unreleased feedback: %s, %v", detail.RejectionFeedback, err)
	}
	if _, err := review.RejectionFeedback(ctx, featureOther, executionID, nil, &saved.Revision); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross-company release: %v", err)
	}
	replacement := draft + " Updated."
	current, err := review.RejectionFeedback(ctx, featureCompany, executionID, &replacement, nil)
	if err != nil || current.Revision == saved.Revision {
		t.Fatalf("revised draft: %+v, %v", current, err)
	}
	if _, err := review.RejectionFeedback(ctx, featureCompany, executionID, nil, &saved.Revision); !errors.Is(err, invwdb.ErrAssessmentConflict) {
		t.Fatalf("stale draft was not rejected: %v", err)
	}
	current, err = review.RejectionFeedback(ctx, featureCompany, executionID, &draft, nil)
	if err != nil {
		t.Fatal(err)
	}
	released, err := review.RejectionFeedback(ctx, featureCompany, executionID, nil, &current.Revision)
	if err != nil || released.ApprovedAt == nil || released.ReleasedAt == nil {
		t.Fatalf("release human feedback = %+v, %v", released, err)
	}
	detail, err = tracking.Get(ctx, featureCandidate, featureApplication)
	if err != nil {
		t.Fatal(err)
	}
	var feedback struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(detail.RejectionFeedback, &feedback); err != nil || feedback.Summary != draft {
		t.Fatalf("released candidate feedback = %s, %v", detail.RejectionFeedback, err)
	}
	changed := "Overwritten feedback"
	if _, err := review.RejectionFeedback(ctx, featureCompany, executionID, &changed, nil); !errors.Is(err, invwdb.ErrAssessmentConflict) {
		t.Fatalf("edit after release: %v", err)
	}
}
