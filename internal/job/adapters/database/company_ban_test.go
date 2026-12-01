package database

import (
	"errors"
	"testing"
	"time"

	invwdb "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestCompanyBanPausesAndRestoresPostingWorkPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at,account_status)
			VALUES(md5('c')::uuid,'C','c@example.test','','',now(),'active'),
			      (md5('new-c')::uuid,'New','new@example.test','','',now(),'active');
		INSERT INTO companies(id,email,password_hash,salt,legal_name,approved)
			VALUES(md5('co')::uuid,'co@example.test','','','Company',true);
		INSERT INTO job_postings(id,company_id,title,status,application_deadline)
			VALUES(md5('j')::uuid,md5('co')::uuid,'Published','published',(now() AT TIME ZONE 'UTC')-interval '1 hour'),
			      (md5('archive')::uuid,md5('co')::uuid,'Archived','archived',NULL),
			      (md5('draft')::uuid,md5('co')::uuid,'Draft','draft',NULL);
		INSERT INTO applications(id,posting_id,cand_id,status,screened_out)
			VALUES(md5('a')::uuid,md5('j')::uuid,md5('c')::uuid,'admitted',false);
		INSERT INTO pipelines(id,posting_id) VALUES(md5('p')::uuid,md5('j')::uuid);
		INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('v')::uuid,md5('p')::uuid,1);
		INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule)
			VALUES(md5('s')::uuid,md5('v')::uuid,'Assessment','assessment',1,'completion'),
			      (md5('future-s')::uuid,md5('v')::uuid,'Future assessment','assessment',3,'completion'),
			      (md5('is')::uuid,md5('v')::uuid,'Interview','interview',2,'completion');
		INSERT INTO pipeline_executions(id,application_id,pipeline_version_id)
			VALUES(md5('pe')::uuid,md5('a')::uuid,md5('v')::uuid);
		INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status,available_at,deadline)
			VALUES(md5('se')::uuid,md5('pe')::uuid,md5('s')::uuid,'in_progress',now(),now()+interval '1 hour'),
			      (md5('future-se')::uuid,md5('pe')::uuid,md5('future-s')::uuid,'available',now()+interval '1 hour',now()+interval '2 hours'),
			      (md5('ise')::uuid,md5('pe')::uuid,md5('is')::uuid,'available',now(),NULL);
		INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline)
			VALUES(md5('i')::uuid,md5('a')::uuid,md5('s')::uuid,'in_progress',now()+interval '1 hour'),
			      (md5('future-i')::uuid,md5('a')::uuid,md5('future-s')::uuid,'available',now()+interval '2 hours');
		INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline)
			VALUES(md5('t')::uuid,md5('se')::uuid,md5('c')::uuid,md5('i')::uuid,'in_progress',now(),now()+interval '1 hour'),
			      (md5('future-t')::uuid,md5('future-se')::uuid,md5('c')::uuid,md5('future-i')::uuid,'available',NULL,now()+interval '2 hours');
		INSERT INTO interviews(id,stage_execution_id,scheduled_start_at,scheduled_end_at,status,provider,provider_meeting_id,join_url)
			VALUES(md5('interview')::uuid,md5('ise')::uuid,now()-interval '2 hours',now()-interval '1 hour',
			'confirmed','fixture','old-meeting','https://example.test/old-meeting');`)
	if err != nil {
		t.Fatal(err)
	}
	var company, posting, candidate, newCandidate, attempt, draft, interview string
	if err := pool.QueryRow(ctx, `SELECT md5('co')::uuid::text, md5('j')::uuid::text, md5('c')::uuid::text,
		md5('new-c')::uuid::text, md5('t')::uuid::text, md5('draft')::uuid::text, md5('interview')::uuid::text`).
		Scan(&company, &posting, &candidate, &newCandidate, &attempt, &draft, &interview); err != nil {
		t.Fatal(err)
	}
	transition := func(banned bool) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "UPDATE companies SET banned = $1 WHERE id = $2::uuid", banned, company); err != nil {
			t.Fatal(err)
		}
		if err := ApplyCompanyBanPostings(ctx, tx, company, banned); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	checkPosting := func(key, want string, fromBan bool) {
		t.Helper()
		var status string
		var provenance bool
		err := pool.QueryRow(ctx, "SELECT status, archived_by_company_ban FROM job_postings WHERE id = md5($1)::uuid", key).Scan(&status, &provenance)
		if err != nil || status != want || provenance != fromBan {
			t.Fatalf("posting %s = %s, ban archive %t, %v", key, status, provenance, err)
		}
	}
	transition(true)
	checkPosting("j", "archived", true)
	checkPosting("draft", "draft", false)
	checkPosting("archive", "archived", false)
	if _, err := NewPostingManagementRepository(pool).Publish(ctx, company, draft); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("banned company publish: %v", err)
	}
	assessment := invwdb.NewAssessmentRepository(pool)
	if allowed, err := assessment.CanRunCode(ctx, candidate, attempt); err != nil || allowed {
		t.Fatalf("run code during suspension = %t, %v", allowed, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE applications SET company_ban_suspended_at = clock_timestamp()-interval '2 hours';
		UPDATE stage_executions SET available_at = clock_timestamp()-interval '3 hours', deadline = clock_timestamp()+interval '1 hour' WHERE id = md5('se')::uuid;
		UPDATE stage_executions SET available_at = clock_timestamp()+interval '1 hour', deadline = clock_timestamp()+interval '2 hours' WHERE id = md5('future-se')::uuid;
		UPDATE assessment_attempts SET company_ban_paused_at = clock_timestamp()-interval '2 hours',
			deadline = clock_timestamp()-interval '1 hour' WHERE id = md5('t')::uuid;
		UPDATE assessment_attempts SET company_ban_paused_at = clock_timestamp()-interval '2 hours',
			deadline = clock_timestamp()+interval '2 hours' WHERE id = md5('future-t')::uuid;`); err != nil {
		t.Fatal(err)
	}
	var futureAvailable, futureDeadline, futureAttemptDeadlineBefore time.Time
	if err := pool.QueryRow(ctx, `SELECT se.available_at, se.deadline, t.deadline FROM stage_executions se
		JOIN assessment_attempts t ON t.stage_execution_id=se.id WHERE se.id=md5('future-se')::uuid`).
		Scan(&futureAvailable, &futureDeadline, &futureAttemptDeadlineBefore); err != nil {
		t.Fatal(err)
	}
	if err := invwdb.SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var attemptStatus, pipelineStatus string
	if err := pool.QueryRow(ctx, "SELECT status FROM assessment_attempts WHERE id = $1::uuid", attempt).Scan(&attemptStatus); err != nil || attemptStatus != "in_progress" {
		t.Fatalf("suspended worker changed attempt to %s: %v", attemptStatus, err)
	}
	if err := pool.QueryRow(ctx, "SELECT status FROM pipeline_executions").Scan(&pipelineStatus); err != nil || pipelineStatus != "suspended" {
		t.Fatalf("pipeline status while banned = %s, %v", pipelineStatus, err)
	}

	transition(false)
	if err := NewPostingLifecycleRepository(pool).ArchiveExpired(ctx); err != nil {
		t.Fatal(err)
	}
	checkPosting("j", "published", false)
	checkPosting("draft", "draft", false)
	checkPosting("archive", "archived", false)
	if _, err := NewApplicationRepository(pool).Apply(ctx, posting, newCandidate); !errors.Is(err, domain.ErrApplicationDeadlinePassed) {
		t.Fatalf("expired reinstated posting returned %v, want deadline passed", err)
	}
	var deadline time.Time
	var pause *time.Time
	if err := pool.QueryRow(ctx, "SELECT a.deadline, a.company_ban_paused_at, p.status FROM assessment_attempts a JOIN stage_executions s ON s.id = a.stage_execution_id JOIN pipeline_executions p ON p.id = s.pipeline_execution_id").
		Scan(&deadline, &pause, &pipelineStatus); err != nil || pause != nil || pipelineStatus != "active" || time.Until(deadline) < 59*time.Minute {
		t.Fatalf("assessment did not resume with remaining time: %v, %v, %s, %v", deadline, pause, pipelineStatus, err)
	}
	var futureAvailableAfter, futureDeadlineAfter, futureAttemptDeadline time.Time
	if err := pool.QueryRow(ctx, `SELECT se.available_at, se.deadline, t.deadline FROM stage_executions se
		JOIN assessment_attempts t ON t.stage_execution_id=se.id WHERE se.id=md5('future-se')::uuid`).
		Scan(&futureAvailableAfter, &futureDeadlineAfter, &futureAttemptDeadline); err != nil ||
		futureAvailableAfter != futureAvailable || futureDeadlineAfter != futureDeadline || futureAttemptDeadline != futureAttemptDeadlineBefore {
		t.Fatalf("future assessment window changed before opening: available=%v/%v deadline=%v/%v attempt=%v err=%v",
			futureAvailableAfter, futureAvailable, futureDeadlineAfter, futureDeadline, futureAttemptDeadline, err)
	}
	var interviewStatus string
	var meeting *string
	if err := pool.QueryRow(ctx, "SELECT status, join_url FROM interviews WHERE id = $1::uuid", interview).Scan(&interviewStatus, &meeting); err != nil || interviewStatus != "reschedule_required" || meeting != nil {
		t.Fatalf("interview did not require new meeting: %s, %v, %v", interviewStatus, meeting, err)
	}
	if _, err := assessment.RecordInterviewOutcome(ctx, interview, company, "", "held"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("recorded an outcome for obsolete interview slot: %v", err)
	}

	// A window can open and reach its original deadline entirely during a ban.
	// Its full duration should still be available after reinstatement.
	transition(true)
	if _, err := pool.Exec(ctx, `
		UPDATE applications SET company_ban_suspended_at = now()-interval '4 hours';
		UPDATE stage_executions SET available_at = now()-interval '3 hours', deadline = now()-interval '2 hours'
		WHERE id = md5('future-se')::uuid;
		UPDATE assessment_attempts SET company_ban_paused_at = now()-interval '4 hours', deadline = now()-interval '2 hours'
		WHERE id = md5('future-t')::uuid;
	`); err != nil {
		t.Fatal(err)
	}
	transition(false)
	var reopened, newDeadline, newAttemptDeadline time.Time
	if err := pool.QueryRow(ctx, `SELECT se.available_at, se.deadline, t.deadline FROM stage_executions se
		JOIN assessment_attempts t ON t.stage_execution_id=se.id WHERE se.id=md5('future-se')::uuid`).
		Scan(&reopened, &newDeadline, &newAttemptDeadline); err != nil ||
		newDeadline.Sub(reopened) != time.Hour || time.Until(newDeadline) < 59*time.Minute ||
		!newAttemptDeadline.Equal(newDeadline) {
		t.Fatalf("window that opened during the ban did not resume: available=%v deadline=%v attempt=%v err=%v",
			reopened, newDeadline, newAttemptDeadline, err)
	}

	// A suspended application may not yet have a pipeline execution.
	if _, err := pool.Exec(ctx, `
		INSERT INTO applications(id,posting_id,cand_id,status,screened_out)
		VALUES (md5('waiting')::uuid,md5('j')::uuid,md5('new-c')::uuid,'admitted',false);
		UPDATE pipelines SET published_version_id=md5('v')::uuid WHERE id=md5('p')::uuid
	`); err != nil {
		t.Fatal(err)
	}
	transition(true)
	if err := NewPostingManagementRepository(pool).SoftDelete(ctx, "", posting, true); err != nil {
		t.Fatal(err)
	}
	transition(false)
	checkPosting("j", "archived", false)
	var retained bool
	if err := pool.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM job_postings WHERE id = $1::uuid", posting).Scan(&retained); err != nil || !retained {
		t.Fatalf("deleted posting was not retained: %t, %v", retained, err)
	}
	if err := invwdb.SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var cancelledApplications, executions int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM applications WHERE status = 'cancelled' AND company_ban_suspended_at IS NULL),
		(SELECT COUNT(*) FROM pipeline_executions),
		(SELECT status FROM pipeline_executions WHERE id = md5('pe')::uuid),
		(SELECT company_ban_paused_at FROM assessment_attempts WHERE id = md5('t')::uuid)`).
		Scan(&cancelledApplications, &executions, &pipelineStatus, &pause); err != nil ||
		cancelledApplications != 2 || executions != 1 || pipelineStatus != "cancelled" || pause != nil {
		t.Fatalf("deleted suspended work: applications=%d, executions=%d, pipeline=%s, pause=%v, err=%v",
			cancelledApplications, executions, pipelineStatus, pause, err)
	}
	if allowed, err := assessment.CanRunCode(ctx, candidate, attempt); err != nil || allowed {
		t.Fatalf("run code after deletion = %t, %v", allowed, err)
	}
}
