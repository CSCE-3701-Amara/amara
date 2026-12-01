package database

import (
	"maps"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/job/application"
	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestAdminReportCountsAcrossPlatform(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	report := application.NewPostingReport(NewPostingReportRepository(pool))

	checkCounts := func(want domain.AdminReport) {
		t.Helper()
		got, err := report.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got.CountsByStatus, want.CountsByStatus) ||
			!maps.Equal(got.ApplicationCountsByStatus, want.ApplicationCountsByStatus) ||
			!maps.Equal(got.CompanyRegistrationCountsByStatus, want.CompanyRegistrationCountsByStatus) ||
			!maps.Equal(got.AccountCounts, want.AccountCounts) {
			t.Fatalf("admin report = %+v, want %+v", got, want)
		}
	}

	checkCounts(domain.AdminReport{
		CountsByStatus:                    map[string]int64{"draft": 0, "published": 0, "archived": 0},
		ApplicationCountsByStatus:         map[string]int64{"admitted": 0, "screened_out": 0},
		CompanyRegistrationCountsByStatus: map[string]int64{"pending_review": 0, "approved": 0, "rejected": 0},
		AccountCounts:                     map[string]int64{"companies": 0, "candidates": 0, "interviewers": 0},
	})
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

		INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ('00000000-0000-4000-8000-000000000003', 'Report Candidate', 'report-candidate@example.test', '', '', now());

		INSERT INTO applications (id, reference_number, posting_id, cand_id, status, created_at)
		SELECT gen_random_uuid(), 840001, p.id, '00000000-0000-4000-8000-000000000003', 'admitted', now()
		FROM job_postings p WHERE p.title = 'Posting one';

		INSERT INTO auth_company_registration_requests
			(id, company_name, registration_number, email, password_hash, salt, status, created_at)
		VALUES
			('00000000-0000-4000-8000-000000000004', 'Pending Company', 'REG-PENDING', 'pending@example.test', '', '', 'pending_review', now()),
			('00000000-0000-4000-8000-000000000005', 'Rejected Company', 'REG-REJECTED', 'rejected@example.test', '', '', 'rejected', now());
	`)
	if err != nil {
		t.Fatal(err)
	}

	checkCounts(domain.AdminReport{
		CountsByStatus:                    map[string]int64{"draft": 2, "published": 2, "archived": 1, "legacy": 1},
		ApplicationCountsByStatus:         map[string]int64{"admitted": 1, "screened_out": 0},
		CompanyRegistrationCountsByStatus: map[string]int64{"pending_review": 1, "approved": 0, "rejected": 1},
		AccountCounts:                     map[string]int64{"companies": 2, "candidates": 1, "interviewers": 0},
	})
}
