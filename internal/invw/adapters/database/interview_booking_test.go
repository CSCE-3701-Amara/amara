package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestInterviewBookingStopsAfterThreeRetriesAndNotifiesParticipants(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	start := time.Now().UTC().Truncate(time.Minute).Add(30 * time.Hour)
	end := start.Add(time.Hour)
	_, err := pool.Exec(ctx, `
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
		VALUES('10000000-0000-0000-0000-000000000001','Candidate','candidate@example.test','','',now());
		INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES('10000000-0000-0000-0000-000000000002','company@example.test','','','Company');
		INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status)
		VALUES('10000000-0000-0000-0000-000000000040','10000000-0000-0000-0000-000000000002','Interviewer','interviewer@example.test','','',now(),'active');
		INSERT INTO job_postings(id,company_id,title)
		VALUES('10000000-0000-0000-0000-000000000003','10000000-0000-0000-0000-000000000002','Engineer');
		INSERT INTO applications(id,posting_id,cand_id,status,submitted_at,screened_out)
		VALUES('10000000-0000-0000-0000-000000000004','10000000-0000-0000-0000-000000000003','10000000-0000-0000-0000-000000000001','admitted',now(),false);
		INSERT INTO pipelines(id,posting_id)
		VALUES('10000000-0000-0000-0000-000000000005','10000000-0000-0000-0000-000000000003');
		INSERT INTO pipeline_versions(id,pipeline_id,version_number,is_published)
		VALUES('10000000-0000-0000-0000-000000000006','10000000-0000-0000-0000-000000000005',1,true);
		UPDATE pipelines SET published_version_id='10000000-0000-0000-0000-000000000006';
	`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO pipeline_stages
		(id,version_id,name,module_type,stage_order,scheduled_start_at,scheduled_end_at,interview_configuration)
		VALUES('10000000-0000-0000-0000-000000000007','10000000-0000-0000-0000-000000000006','Interview','live_interview',1,$1,$2,'{"durationMinutes":60}')`, start.Add(-time.Hour), end.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, insert := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO pipeline_executions(id,application_id,pipeline_version_id,status)
			VALUES('10000000-0000-0000-0000-000000000008','10000000-0000-0000-0000-000000000004','10000000-0000-0000-0000-000000000006','active')`, nil},
		{`INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status,available_at,deadline)
			VALUES('10000000-0000-0000-0000-000000000009','10000000-0000-0000-0000-000000000008','10000000-0000-0000-0000-000000000007','available',now(),$1)`, []any{end.Add(time.Hour)}},
		{`INSERT INTO interviews(id,stage_execution_id,scheduled_start_at,scheduled_end_at,status,rubric_snapshot)
			VALUES('10000000-0000-0000-0000-000000000010','10000000-0000-0000-0000-000000000009',$1,$2,'pending_confirmation','[]')`, []any{start, end}},
		{`INSERT INTO interviewer_assignments(interview_id,interviewer_id,interviewer_email,available_slots)
			VALUES('10000000-0000-0000-0000-000000000010','10000000-0000-0000-0000-000000000040','interviewer@example.test',jsonb_build_array(jsonb_build_object('startAt',$1::timestamptz,'endAt',$2::timestamptz)))`, []any{start, end}},
		{`INSERT INTO interview_google_connections(account_id,account_type,google_email,encrypted_refresh_token)
			VALUES('10000000-0000-0000-0000-000000000002','company','company@example.test','encrypted-test-token')`, nil},
	} {
		if _, err := pool.Exec(ctx, insert.query, insert.args...); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewInterviewRepository(pool)
	if _, err := repo.QueueConfirmation(ctx, "10000000-0000-0000-0000-000000000010", "10000000-0000-0000-0000-000000000001", InterviewSlot{StartAt: start, EndAt: end}); err != nil {
		t.Fatalf("queue confirmation: %v", err)
	}
	calls := 0
	schedule := func(_ context.Context, _ GoogleConnection, _ string, _ []string, _ string, _, _ time.Time) (string, string, error) {
		calls++
		return "", "", errors.New("calendar temporarily unavailable")
	}
	for attempt := 1; attempt <= 4; attempt++ {
		worked, err := repo.ProcessNextBooking(ctx, schedule)
		if !worked || err != nil {
			t.Fatalf("booking attempt %d: worked=%v err=%v", attempt, worked, err)
		}
		if attempt < 4 {
			if _, err := pool.Exec(ctx, `UPDATE interview_booking_requests SET next_attempt_at=statement_timestamp() WHERE interview_id=$1::uuid AND finished_at IS NULL`, "10000000-0000-0000-0000-000000000010"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if calls != 4 {
		t.Fatalf("provider calls=%d, want initial attempt plus three retries", calls)
	}
	var attempts int
	var outcome string
	var finished bool
	if err := pool.QueryRow(ctx, `SELECT attempt_count,outcome,finished_at IS NOT NULL
		FROM interview_booking_requests WHERE interview_id=$1::uuid`, "10000000-0000-0000-0000-000000000010").Scan(&attempts, &outcome, &finished); err != nil {
		t.Fatal(err)
	}
	if attempts != 4 || outcome != "choose_another_slot" || !finished {
		t.Fatalf("booking terminal state: attempts=%d outcome=%q finished=%v", attempts, outcome, finished)
	}
	var notices int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE event_type='interview.choose_another_slot'`).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 2 {
		t.Fatalf("participant notices=%d, want candidate and interviewer notifications", notices)
	}
	worked, err := repo.ProcessNextBooking(ctx, schedule)
	if err != nil || worked || calls != 4 {
		t.Fatalf("finished booking was retried: worked=%v calls=%d err=%v", worked, calls, err)
	}
}
