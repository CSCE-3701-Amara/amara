package database

import (
	"errors"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
	jobdatabase "github.com/CSCE-3701-Amara/amara/internal/job/adapters/database"
	jobdomain "github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestFeedSalaryFiltersAndCompanyEligibilityPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO companies (id,email,password_hash,salt,legal_name,approved)
 VALUES (md5('feed-company')::uuid,'feed@example.test','','','Feed company',true);
 INSERT INTO job_postings (id,company_id,title,status,published_at,salary_min,salary_max,salary_visible)
 VALUES (md5('visible')::uuid,md5('feed-company')::uuid,'Visible','published',now(),40000,70000,true),
 (md5('hidden')::uuid,md5('feed-company')::uuid,'Hidden','published',now(),40000,70000,false),
 (md5('unset')::uuid,md5('feed-company')::uuid,'Unset','published',now(),40000,70000,NULL);
 `)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewJobFeedRepository(pool)
	for _, filter := range []ports.JobFeedQuery{{Limit: 10, SalaryMin: new(int32(45000))}, {Limit: 10, SalaryMax: new(int32(65000))}} {
		result, err := repo.ListPublished(ctx, filter)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Postings) != 1 || result.Postings[0].Title != "Visible" {
			t.Errorf("salary filter revealed hidden ranges: %+v", result.Postings)
		}
	}
	for _, field := range []string{"banned", "deactivated_at", "deleted_at"} {
		t.Run(field, func(t *testing.T) {
			value, clear := "now()", "NULL"
			if field == "banned" {
				value, clear = "true", "false"
			}
			if _, err := pool.Exec(ctx, "UPDATE companies SET "+field+"="+value); err != nil {
				t.Fatal(err)
			}
			result, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Postings) != 0 {
				t.Errorf("%s company still in feed: %d postings", field, len(result.Postings))
			}
			if _, err := pool.Exec(ctx, "UPDATE companies SET "+field+"="+clear); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// "%" and "_" typed into the search box are literal characters, not wildcards.
func TestFeedTitleSearchMatchesWildcardsLiterallyPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
 INSERT INTO companies (id,email,password_hash,salt,legal_name,approved)
 VALUES (md5('search-company')::uuid,'search@example.test','','','Search company',true);
 INSERT INTO job_postings (id,company_id,title,status,published_at)
 VALUES (md5('percent')::uuid,md5('search-company')::uuid,'100% remote','published',now()),
 (md5('plain')::uuid,md5('search-company')::uuid,'1000 offices','published',now()),
 (md5('under')::uuid,md5('search-company')::uuid,'snake_case role','published',now()),
 (md5('other')::uuid,md5('search-company')::uuid,'snakeXcase role','published',now());`); err != nil {
		t.Fatal(err)
	}
	repo := NewJobFeedRepository(pool)
	for query, want := range map[string]string{"100%": "100% remote", "snake_case": "snake_case role"} {
		result, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 10, Title: query})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Postings) != 1 || result.Postings[0].Title != want {
			t.Errorf("search %q returned %+v, want only %q", query, result.Postings, want)
		}
	}
}

func TestFeedCompanyFilterAndPostingCapacityPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
 INSERT INTO companies (id,email,password_hash,salt,legal_name,display_name)
 VALUES (md5('lab')::uuid,'lab@example.test','','','Lab Holdings','Cairo Labs'),
        (md5('other-company')::uuid,'other@example.test','','','Other Labs',NULL);
 INSERT INTO candidates (id,name,email,password_hash,salt,created_at)
 VALUES (md5('applicant')::uuid,'Applicant','applicant@example.test','','',now());
 INSERT INTO job_postings (id,company_id,title,status,published_at,max_applications)
 VALUES (md5('open')::uuid,md5('lab')::uuid,'Backend engineer','published',now(),2),
        (md5('full')::uuid,md5('lab')::uuid,'Backend lead','published',now(),1),
        (md5('different-title')::uuid,md5('lab')::uuid,'Web developer','published',now(),NULL),
        (md5('different-company')::uuid,md5('other-company')::uuid,'Backend engineer','published',now(),NULL);
 INSERT INTO applications (id,reference_number,posting_id,cand_id,status)
 VALUES (md5('application')::uuid,1,md5('full')::uuid,md5('applicant')::uuid,'submitted');
`); err != nil {
		t.Fatal(err)
	}
	repo := NewJobFeedRepository(pool)
	for company, want := range map[string]string{"cairo": "Cairo Labs", "other": "Other Labs"} {
		result, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 10, Company: company, Title: "Backend"})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Postings) != 1 || result.Postings[0].Title != "Backend engineer" ||
			result.Postings[0].CompanyName != want {
			t.Errorf("company filter %q returned %+v, want one available Backend engineer role at %s", company, result.Postings, want)
		}
	}
}

func TestPublishedUpcomingPostingAppearsBeforeApplicationsOpenPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
 INSERT INTO companies(id,email,password_hash,salt,legal_name,approved)
 VALUES(md5('upcoming-company')::uuid,'upcoming-company@example.test','','','Upcoming company',true);
 INSERT INTO candidates(id,name,email,password_hash,salt,created_at,account_status)
 VALUES(md5('upcoming-candidate')::uuid,'Candidate','upcoming-candidate@example.test','','',now(),'active');
 INSERT INTO job_postings(id,company_id,title,status,application_opening,application_deadline)
 VALUES(md5('upcoming-job')::uuid,md5('upcoming-company')::uuid,'Upcoming role','draft',now()+interval '1 day',now()+interval '7 days'),
       (md5('other-draft')::uuid,md5('upcoming-company')::uuid,'Other draft','draft',NULL,NULL);
 INSERT INTO job_postings(id,company_id,title,status,published_at,application_deadline)
 VALUES(md5('expired-job')::uuid,md5('upcoming-company')::uuid,'Expired role','published',now()-interval '7 days',now()-interval '1 day');
 `); err != nil {
		t.Fatal(err)
	}
	var company, posting, candidate string
	if err := pool.QueryRow(ctx, `SELECT md5('upcoming-company')::uuid::text,md5('upcoming-job')::uuid::text,md5('upcoming-candidate')::uuid::text`).Scan(&company, &posting, &candidate); err != nil {
		t.Fatal(err)
	}
	repo := NewJobFeedRepository(pool)
	before, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 20})
	if err != nil || len(before.Postings) != 0 {
		t.Fatalf("draft or expired posting was exposed: %v, %v", before, err)
	}
	published, err := jobdatabase.NewPostingManagementRepository(pool).Publish(ctx, company, posting)
	if err != nil || published.Status != jobdomain.PostingPublished {
		t.Fatalf("publish: %v", err)
	}
	result, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 20})
	if err != nil || len(result.Postings) != 1 || result.Postings[0].ID != posting || result.Postings[0].ApplicationOpening == nil {
		t.Fatalf("published upcoming posting missing from feed: %v, %v", result, err)
	}
	interest := NewJobInterestRepository(pool)
	if saved, err := interest.SavePosting(ctx, candidate, posting); err != nil || !saved {
		t.Fatalf("cannot save upcoming posting: %v", err)
	}
	if followed, err := interest.FollowCompany(ctx, candidate, company); err != nil || !followed {
		t.Fatalf("cannot follow upcoming posting's company: %v", err)
	}
	for _, kind := range []ports.FeedInterest{ports.FeedSaved, ports.FeedFollowing} {
		page, err := repo.ListPublished(ctx, ports.JobFeedQuery{Limit: 20, CandidateID: candidate, Interest: kind})
		if err != nil || len(page.Postings) != 1 || page.Postings[0].ID != posting {
			t.Fatalf("upcoming posting missing from %v feed: %v", kind, err)
		}
	}
	if _, err := jobdatabase.NewApplicationRepository(pool).Apply(ctx, posting, candidate); !errors.Is(err, jobdomain.ErrApplicationNotOpenYet) {
		t.Fatalf("early submission was not rejected: %v", err)
	}
	var applications int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM applications WHERE posting_id=$1::uuid`, posting).Scan(&applications); err != nil || applications != 0 {
		t.Fatal("early submission left a partial application")
	}
}
