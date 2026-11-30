package database

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestAdmissionCompanyEligibilityAndConcurrentCapPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO companies(id,email,password_hash,salt,legal_name,approved)
 VALUES(md5('admission-company')::uuid,'admission@example.test','','','Company',true);
 INSERT INTO candidates(id,name,email,password_hash,salt,created_at,account_status)
 SELECT md5('candidate-'||n)::uuid,'Candidate',n||'@example.test','','',now(),'active' FROM generate_series(1,3)n;
 INSERT INTO job_postings(id,company_id,title,status,published_at,max_applications)
 VALUES(md5('admission-job')::uuid,md5('admission-company')::uuid,'Role','published',now(),1);
 `)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewApplicationRepository(pool)
	var posting, candidate string
	if err := pool.QueryRow(ctx, "SELECT md5('admission-job')::uuid::text,md5('candidate-1')::uuid::text").Scan(&posting, &candidate); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"banned", "deactivated_at", "deleted_at"} {
		t.Run("reject "+field+" employer", func(t *testing.T) {
			value, clear := "now()", "NULL"
			if field == "banned" {
				value, clear = "true", "false"
			}
			if _, err := pool.Exec(ctx, "UPDATE companies SET "+field+"="+value); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.Apply(ctx, posting, candidate); !errors.Is(err, domain.ErrApplicationPostingUnavailable) {
				t.Errorf("ineligible employer admitted application: %v", err)
			}
			if _, err := pool.Exec(ctx, "DELETE FROM applications"); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, "UPDATE companies SET "+field+"="+clear); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("concurrent applications cannot exceed cap", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make(chan error, 3)
		for n := 1; n <= 3; n++ {
			var id string
			if err := pool.QueryRow(ctx, "SELECT md5('candidate-'||$1::text)::uuid::text", strconv.Itoa(n)).Scan(&id); err != nil {
				t.Fatal(err)
			}
			wg.Go(func() { _, err := repo.Apply(ctx, posting, id); errs <- err })
		}
		wg.Wait()
		close(errs)
		success, full := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, domain.ErrApplicationLimitReached) {
				full++
			} else {
				t.Errorf("unexpected admission error: %v", err)
			}
		}
		if success != 1 || full != 2 {
			t.Errorf("admissions=%d, cap rejections=%d", success, full)
		}
	})
}

func TestAdmissionScreensByExperienceInsteadOfAmaratPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const company = "00000000-0000-0000-0000-000000000001"
	const posting = "00000000-0000-0000-0000-000000000002"
	const noMinimum = "00000000-0000-0000-0000-000000000003"
	const qualified = "00000000-0000-0000-0000-000000000004"
	const inexperienced = "00000000-0000-0000-0000-000000000005"
	const unknown = "00000000-0000-0000-0000-000000000006"
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id, email, password_hash, salt, legal_name, approved)
		VALUES ('00000000-0000-0000-0000-000000000001', 'screening@example.test', '', '', 'Company', true);
		INSERT INTO job_postings (id, company_id, title, status, published_at, minimum_years_of_experience)
		VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'Role', 'published', now(), 3),
		       ('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', 'Open role', 'published', now(), NULL);
		INSERT INTO candidates (id, name, email, password_hash, salt, created_at, account_status, years_of_experience)
		VALUES ('00000000-0000-0000-0000-000000000004', 'At threshold', 'at@example.test', '', '', now(), 'active', 3),
		       ('00000000-0000-0000-0000-000000000005', 'Below threshold', 'below@example.test', '', '', now(), 'active', 2),
		       ('00000000-0000-0000-0000-000000000006', 'Missing experience', 'missing@example.test', '', '', now(), 'active', NULL);
		INSERT INTO job_posting_amarat (id, posting_id, amara_title)
		VALUES (gen_random_uuid(), '00000000-0000-0000-0000-000000000002', 'Legacy Amara');
		INSERT INTO candidate_amarat (cand_id, amara_title)
		VALUES ('00000000-0000-0000-0000-000000000005', 'Legacy Amara');
	`)
	if err != nil {
		t.Fatal(err)
	}
	manager := NewPostingManagementRepository(pool)
	config, err := manager.Get(ctx, company, posting)
	if err != nil || config.MinimumYearsOfExperience == nil || *config.MinimumYearsOfExperience != 3 {
		t.Fatalf("posting configuration: %+v, %v", config, err)
	}
	repo := NewApplicationRepository(pool)
	legacy := domain.Posting{Requirements: []domain.Requirement{{Text: "Minimum five years of experience", Type: "must_have"}}}.Normalized()
	if legacy.Requirements[0].Type != "nice_to_have" {
		t.Fatal("legacy text must be retained for manual review")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO job_posting_requirements (id, posting_id, requirement_text, requirement_type)
		VALUES (gen_random_uuid(), $1::uuid, $2, $3)`, noMinimum, legacy.Requirements[0].Text, legacy.Requirements[0].Type); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ posting, candidate, status string }{
		{posting, qualified, domain.ApplicationAdmitted},
		{posting, inexperienced, domain.ApplicationScreenedOut},
		{posting, unknown, domain.ApplicationScreenedOut},
		{noMinimum, unknown, domain.ApplicationAdmitted},
	} {
		got, err := repo.Apply(ctx, tc.posting, tc.candidate)
		screenedOut := tc.status == domain.ApplicationScreenedOut
		if err != nil || got.Status != tc.status || got.ScreenedOut != screenedOut ||
			(len(got.FailedScreeningCriteria) > 0) != screenedOut || len(got.FailedAmarat) != 0 {
			t.Fatalf("application for %s: %+v, %v; want %s", tc.candidate, got, err, tc.status)
		}
	}
	five := int32(5)
	config.Title, config.SeniorityLevel, config.EmploymentType = "Updated role", "junior", "remote full-time"
	if _, err := manager.Update(ctx, company, posting, config); err != nil {
		t.Fatalf("unrelated edit should succeed: %v", err)
	}
	for _, change := range []*int32{nil, &five} {
		config.MinimumYearsOfExperience = change
		if _, err := manager.Update(ctx, company, posting, config); !errors.Is(err, domain.ErrExperienceThresholdLocked) {
			t.Fatalf("changing the threshold should fail: %v", err)
		}
	}
	config.MinimumYearsOfExperience = &five
	if _, err := manager.Update(ctx, company, noMinimum, config); !errors.Is(err, domain.ErrExperienceThresholdLocked) {
		t.Fatalf("adding a threshold after an application should fail: %v", err)
	}
	screenedOut := true
	page, err := repo.ListForPosting(ctx, company, posting, "", &screenedOut, 1, 0)
	var result struct {
		Data []struct {
			ScreeningSummary string
			Application      struct{ ScreenedOut, IdentityHidden bool }
		}
		Pagination struct{ Total int }
	}
	if err != nil || json.Unmarshal(page, &result) != nil || result.Pagination.Total != 2 ||
		len(result.Data) != 1 || result.Data[0].ScreeningSummary == "" ||
		!result.Data[0].Application.ScreenedOut || !result.Data[0].Application.IdentityHidden {
		t.Fatalf("company screening results: %s, %v", page, err)
	}
	if _, err := repo.ListForPosting(ctx, qualified, posting, "", &screenedOut, 20, 0); !errors.Is(err, domain.ErrPostingNotFound) {
		t.Fatalf("cross-company screening results: %v", err)
	}
}
