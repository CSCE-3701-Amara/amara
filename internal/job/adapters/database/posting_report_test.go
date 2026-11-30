package database

import (
	"maps"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/job/application"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestPostingReportCountsNonDeletedPostingsByStatus(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	report := application.NewPostingReport(NewPostingReportRepository(pool))

	checkCounts := func(want map[string]int64) {
		t.Helper()
		got, err := report.CountByStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, want) {
			t.Fatalf("posting counts = %v, want %v", got, want)
		}
	}

	checkCounts(map[string]int64{"draft": 0, "published": 0, "archived": 0})
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id, email, password_hash, salt, legal_name, approved)
		VALUES
			('00000000-0000-4000-8000-000000000001', 'company1@example.test', '', '', 'Company One', true),
			('00000000-0000-4000-8000-000000000002', 'company2@example.test', '', '', 'Company Two', true);

		INSERT INTO job_postings (id, company_id, title, status, deleted_at)
		VALUES
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000001', 'Draft role', 'draft', NULL),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000001', 'Legacy draft', NULL, NULL),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000001', 'Posting one', 'published', NULL),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000002', 'Posting two', 'published', NULL),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000002', 'Archived role', 'archived', NULL),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000002', 'Deleted role', 'published', now()),
			(gen_random_uuid(), '00000000-0000-4000-8000-000000000002', 'Legacy role', 'legacy', NULL);
	`)
	if err != nil {
		t.Fatal(err)
	}

	checkCounts(map[string]int64{"draft": 2, "published": 2, "archived": 1, "legacy": 1})
}
