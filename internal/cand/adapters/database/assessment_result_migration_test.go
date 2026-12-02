package database

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCandidateResultsRecoverFromRecordedButRevertedFeedbackMigration(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, candidateFeatureFixture+`
		INSERT INTO application_assessments(application_id,assessment_id,status)
		VALUES('00000000-0000-0000-0000-000000000130',md5('repair-legacy-result')::uuid,'completed');
		ALTER TABLE application_assessments
			DROP COLUMN evaluation_status,DROP COLUMN passed,DROP COLUMN evaluated_at,
			DROP COLUMN result_disclosed_at,DROP COLUMN feedback_text,DROP COLUMN feedback_strengths,
			DROP COLUMN areas_for_improvement,DROP COLUMN feedback_is_ai_generated,DROP COLUMN feedback_disclosed_at;`); err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentResultRepository(pool)
	if _, _, err := repo.ListByCandidateApplication(ctx, featureCandidate, featureApplication); err == nil {
		t.Fatal("expected the old schema to reproduce the candidate results query failure")
	}
	_, file, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../supabase/migrations/20261202000001_repair_candidate_assessment_results.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	results, found, err := repo.ListByCandidateApplication(ctx, featureCandidate, featureApplication)
	if err != nil || !found || len(results) != 1 || results[0].Status != "pending" || results[0].Outcome != nil || results[0].Feedback != nil {
		t.Fatalf("repaired legacy results must preserve the row without inventing a decision: %+v found=%t err=%v", results, found, err)
	}
}
