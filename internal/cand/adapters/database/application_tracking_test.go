package database

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestApplicationTrackingPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.Postgres(t)
	var err error

	const candidate = "00000000-0000-0000-0000-000000000001"
	const other = "00000000-0000-0000-0000-000000000002"
	const rejected = "00000000-0000-0000-0000-000000000031"
	_, err = pool.Exec(ctx, `
		INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Owner', 'owner@example.test', '', '', now()),
		       ('00000000-0000-0000-0000-000000000002', 'Other', 'other@example.test', '', '', now());
		INSERT INTO companies (id, email, password_hash, salt, legal_name)
		VALUES ('00000000-0000-0000-0000-000000000010', 'company@example.test', '', '', 'Company');
		INSERT INTO job_postings (id, company_id, title)
		SELECT ('00000000-0000-0000-0000-00000000002' || n)::uuid,
		       '00000000-0000-0000-0000-000000000010', 'Role ' || n
		FROM generate_series(1, 3) AS n;
		INSERT INTO applications (id, posting_id, cand_id, status, submitted_at, screened_out, final_feedback)
		VALUES
		('00000000-0000-0000-0000-000000000031', '00000000-0000-0000-0000-000000000021', '00000000-0000-0000-0000-000000000001', 'admitted', now(), false, 'Private until released'),
		('00000000-0000-0000-0000-000000000032', '00000000-0000-0000-0000-000000000022', '00000000-0000-0000-0000-000000000001', 'admitted', now() - interval '1 day', false, NULL),
		('00000000-0000-0000-0000-000000000033', '00000000-0000-0000-0000-000000000023', '00000000-0000-0000-0000-000000000001', 'admitted', now() - interval '2 days', true, NULL),
		('00000000-0000-0000-0000-000000000034', '00000000-0000-0000-0000-000000000021', '00000000-0000-0000-0000-000000000002', 'admitted', now(), false, NULL);
		INSERT INTO pipelines (id, posting_id, anonymity_enabled, identity_reveal_point)
		VALUES ('00000000-0000-0000-0000-000000000040', '00000000-0000-0000-0000-000000000021', true, 'finalist');
		INSERT INTO pipeline_versions (id, version_number, pipeline_id)
		VALUES ('00000000-0000-0000-0000-000000000041', 1, '00000000-0000-0000-0000-000000000040');
		INSERT INTO pipeline_stages (id, version_id, name, module_type, stage_order, advancement_rule)
		VALUES ('00000000-0000-0000-0000-000000000061', '00000000-0000-0000-0000-000000000041', 'Active stage', 'assessment', 1, 'completion'),
		       ('00000000-0000-0000-0000-000000000062', '00000000-0000-0000-0000-000000000041', 'Completed stage', 'assessment', 2, 'completion');
		INSERT INTO pipeline_executions (id, application_id, pipeline_version_id, status, rejection_feedback, feedback_released_at)
		VALUES
		('00000000-0000-0000-0000-000000000051', '00000000-0000-0000-0000-000000000031', '00000000-0000-0000-0000-000000000041', 'rejected', '{"summary":"Try again"}', now() + interval '1 hour'),
		('00000000-0000-0000-0000-000000000052', '00000000-0000-0000-0000-000000000032', '00000000-0000-0000-0000-000000000041', 'active', NULL, NULL);
		INSERT INTO stage_executions (id, pipeline_execution_id, stage_id, status)
		VALUES ('00000000-0000-0000-0000-000000000071', '00000000-0000-0000-0000-000000000052', '00000000-0000-0000-0000-000000000061', 'in_progress'),
		       ('00000000-0000-0000-0000-000000000072', '00000000-0000-0000-0000-000000000052', '00000000-0000-0000-0000-000000000062', 'passed');
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewApplicationTrackingRepository(pool)
	page, err := repo.List(ctx, candidate, domain.ApplicationFilter{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if page.Pagination.Total != 3 || len(page.Data) != 3 {
		t.Fatalf("unexpected history: %+v", page)
	}
	for i, want := range []struct {
		status string
		closed bool
	}{{"rejected", true}, {"in_progress", false}, {"screened_out", true}} {
		if row := page.Data[i]; row.Status != want.status || row.Closed != want.closed {
			t.Fatalf("row %d = %+v, want %+v", i, row, want)
		}
	}
	for _, offset := range []int{0, 1} {
		page, err := repo.List(ctx, candidate, domain.ApplicationFilter{Limit: 1, Offset: offset, Status: "rejected"})
		if err != nil || page.Pagination.Total != 1 || len(page.Data) != 1-offset ||
			(offset == 0 && page.Data[0].ID != rejected) {
			t.Fatalf("filtered history at offset %d: %+v, %v", offset, page, err)
		}
	}

	if _, err := repo.Get(ctx, other, rejected); !errors.Is(err, domain.ErrApplicationNotFound) {
		t.Fatalf("cross-candidate detail error = %v, want not found", err)
	}
	detail, err := repo.Get(ctx, candidate, rejected)
	if err != nil || !detail.IdentityHidden || detail.PipelineExecutionID == nil ||
		detail.FinalFeedback != nil || detail.RejectionFeedback != nil {
		t.Fatalf("detail before release: %+v, %v", detail, err)
	}

	_, err = pool.Exec(ctx, `
		UPDATE pipeline_executions SET feedback_released_at = now() - interval '1 minute' WHERE application_id = $1::uuid
	`, rejected)
	if err != nil {
		t.Fatal(err)
	}
	detail, err = repo.Get(ctx, candidate, rejected)
	if err != nil || detail.FinalFeedback == nil || *detail.FinalFeedback != "Private until released" ||
		!strings.Contains(string(detail.RejectionFeedback), "Try again") {
		t.Fatalf("detail after release: %+v, %v", detail, err)
	}

	if _, err := repo.Withdraw(ctx, candidate, rejected, "This application is already complete."); !errors.Is(err, domain.ErrApplicationWithdrawalConflict) {
		t.Fatalf("completed application withdrawal error = %v, want conflict", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO offers(id,application_id,job_title,compensation_summary,
		proposed_start_date,response_deadline,status,response,responded_at)
		VALUES(gen_random_uuid(),'00000000-0000-0000-0000-000000000034','Role','Terms',
			current_date,now()+interval '1 day','accepted','accepted',now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO offers(id,application_id,job_title,compensation_summary,
		proposed_start_date,response_deadline)
		VALUES('00000000-0000-0000-0000-000000000080','00000000-0000-0000-0000-000000000032','Role','Terms',
			current_date,now()+interval '1 day')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Withdraw(ctx, other, "00000000-0000-0000-0000-000000000034", "Accepted another role."); !errors.Is(err, domain.ErrApplicationWithdrawalConflict) {
		t.Fatalf("accepted-offer application withdrawal error = %v, want conflict", err)
	}
	withdrawn, err := repo.Withdraw(ctx, candidate, "00000000-0000-0000-0000-000000000032", "Accepted another role.")
	if err != nil || withdrawn.Status != "withdrawn" || !withdrawn.Closed || withdrawn.WithdrawnAt == nil {
		t.Fatalf("withdraw application: %+v, %v", withdrawn, err)
	}
	var appStatus, reason, executionStatus, activeStageStatus, completedStageStatus, offerStatus string
	var offerWithdrawnAt *time.Time
	err = pool.QueryRow(ctx, `SELECT a.status, a.withdrawal_reason, pe.status,
		(SELECT status FROM stage_executions WHERE id = '00000000-0000-0000-0000-000000000071'),
		(SELECT status FROM stage_executions WHERE id = '00000000-0000-0000-0000-000000000072'),
		o.status, o.withdrawn_at
		FROM applications a JOIN pipeline_executions pe ON pe.application_id = a.id
		JOIN offers o ON o.application_id = a.id
		WHERE a.id = '00000000-0000-0000-0000-000000000032'`).Scan(
		&appStatus, &reason, &executionStatus, &activeStageStatus, &completedStageStatus, &offerStatus, &offerWithdrawnAt)
	if err != nil || appStatus != "withdrawn" || reason != "Accepted another role." || executionStatus != "withdrawn" ||
		activeStageStatus != "cancelled" || completedStageStatus != "passed" ||
		offerStatus != "withdrawn" || offerWithdrawnAt == nil {
		t.Fatalf("withdrawal persistence = %q, %q, %q, stages %q/%q, offer %q at %v, %v",
			appStatus, reason, executionStatus, activeStageStatus, completedStageStatus, offerStatus, offerWithdrawnAt, err)
	}
	if _, err := repo.Withdraw(ctx, other, "00000000-0000-0000-0000-000000000032", "Not the owner."); !errors.Is(err, domain.ErrApplicationNotFound) {
		t.Fatalf("cross-candidate withdrawal error = %v, want not found", err)
	}

	// Withdrawal must also close a company-ban-suspended pipeline so it cannot
	// resume when the company is reinstated.
	if _, err := pool.Exec(ctx, `UPDATE applications SET status='admitted',withdrawn_at=NULL,withdrawal_reason=NULL
 WHERE id='00000000-0000-0000-0000-000000000032';
 UPDATE pipeline_executions SET status='suspended',completed_at=NULL WHERE id='00000000-0000-0000-0000-000000000052';
 UPDATE stage_executions SET status='in_progress',completed_at=NULL WHERE id='00000000-0000-0000-0000-000000000071';`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Withdraw(ctx, candidate, "00000000-0000-0000-0000-000000000032", "No longer interested."); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT pe.status,se.status FROM pipeline_executions pe
 JOIN stage_executions se ON se.pipeline_execution_id=pe.id WHERE se.id='00000000-0000-0000-0000-000000000071'`).Scan(&executionStatus, &activeStageStatus); err != nil {
		t.Fatal(err)
	}
	if executionStatus != "withdrawn" || activeStageStatus != "cancelled" {
		t.Fatalf("suspended pipeline was not closed: %s/%s", executionStatus, activeStageStatus)
	}
}
