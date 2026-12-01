package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ApplyCompanyBanPostings runs inside the AUTH transaction that locks and mutates the company.
func ApplyCompanyBanPostings(ctx context.Context, tx pgx.Tx, companyID string, banned bool) error {
	var now time.Time
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return fmt.Errorf("read company ban transition time: %w", err)
	}
	var statements []string
	if banned {
		statements = suspendCompanyPostingWork
	} else {
		statements = resumeCompanyPostingWork
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement, companyID, now); err != nil {
			return fmt.Errorf("apply company ban posting lifecycle: %w", err)
		}
	}
	return nil
}

var suspendCompanyPostingWork = []string{
	`UPDATE job_postings
	SET status = 'archived', archived_at = $2::timestamptz::timestamp, archived_by_company_ban = TRUE, updated_at = $2::timestamptz::timestamp
	WHERE company_id = $1::uuid AND deleted_at IS NULL AND status = 'published'`,
	`UPDATE applications a SET company_ban_suspended_at = $2::timestamptz
	FROM job_postings j
	WHERE j.id = a.posting_id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND a.company_ban_suspended_at IS NULL AND a.withdrawn_at IS NULL
		AND a.screened_out IS NOT TRUE AND a.final_decision IS NULL
		AND COALESCE(a.status, '') NOT IN ('withdrawn', 'screened_out', 'rejected', 'completed', 'cancelled', 'closed')
		AND NOT EXISTS (SELECT 1 FROM pipeline_executions pe WHERE pe.application_id = a.id AND pe.status <> 'active')`,
	`UPDATE pipeline_executions pe SET status = 'suspended', updated_at = $2::timestamptz
	FROM applications a JOIN job_postings j ON j.id = a.posting_id
	WHERE a.id = pe.application_id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND a.company_ban_suspended_at = $2::timestamptz AND pe.status = 'active'`,
	`UPDATE assessment_attempts t SET company_ban_paused_at = $2::timestamptz
	FROM stage_executions se
	JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
	JOIN applications a ON a.id = pe.application_id
	JOIN job_postings j ON j.id = a.posting_id
	WHERE t.stage_execution_id = se.id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND a.company_ban_suspended_at = $2::timestamptz AND pe.status = 'suspended'
		AND t.status IN ('available', 'in_progress')`,
	`UPDATE interviews i SET status = 'reschedule_required', provider = NULL, provider_meeting_id = NULL,
		join_url = NULL, updated_at = $2::timestamptz
	FROM stage_executions se
	JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
	JOIN applications a ON a.id = pe.application_id
	JOIN job_postings j ON j.id = a.posting_id
	WHERE i.stage_execution_id = se.id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND a.company_ban_suspended_at = $2::timestamptz AND pe.status = 'suspended'
		AND i.status IN ('confirmed', 'pending_confirmation')`,
}

// Resume clocks from the later of the ban and the assessment opening. A clock
// that was paused before its deadline still has time left even if its old deadline
// passed during the ban. Update attempts before shifting stage availability.
var resumeCompanyPostingWork = []string{
	`WITH resumed AS (
		UPDATE assessment_attempts t SET
			deadline = CASE
				WHEN t.deadline > GREATEST(se.available_at, t.company_ban_paused_at)
				THEN t.deadline + GREATEST(interval '0', $2::timestamptz - GREATEST(se.available_at, t.company_ban_paused_at))
				ELSE t.deadline
			END,
			company_ban_paused_at = NULL
		FROM stage_executions se
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications a ON a.id = pe.application_id
		JOIN job_postings j ON j.id = a.posting_id
		WHERE t.stage_execution_id = se.id AND j.company_id = $1::uuid AND j.archived_by_company_ban
			AND j.deleted_at IS NULL AND a.company_ban_suspended_at IS NOT NULL AND t.company_ban_paused_at IS NOT NULL
		RETURNING t.instance_id, t.deadline
	)
	UPDATE assessment_instances i SET deadline = resumed.deadline AT TIME ZONE 'UTC'
	FROM resumed WHERE i.id = resumed.instance_id`,
	`WITH paused AS (
		SELECT se.id, $2::timestamptz - GREATEST(se.available_at, a.company_ban_suspended_at) AS duration
		FROM stage_executions se
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications a ON a.id = pe.application_id
		JOIN job_postings j ON j.id = a.posting_id
		JOIN pipeline_stages ps ON ps.id = se.stage_id AND ps.version_id = pe.pipeline_version_id
		WHERE ps.module_type = 'assessment' AND se.status IN ('available', 'in_progress')
			AND j.company_id = $1::uuid AND j.archived_by_company_ban AND j.deleted_at IS NULL
			AND a.company_ban_suspended_at IS NOT NULL AND pe.status = 'suspended'
			AND (se.deadline IS NULL OR se.deadline > GREATEST(se.available_at, a.company_ban_suspended_at))
	)
	UPDATE stage_executions se SET
		available_at = se.available_at + paused.duration,
		deadline = se.deadline + paused.duration
	FROM paused WHERE paused.id = se.id AND paused.duration > interval '0'`,
	`UPDATE pipeline_executions pe SET status = 'active', updated_at = $2::timestamptz
	FROM applications a JOIN job_postings j ON j.id = a.posting_id
	WHERE a.id = pe.application_id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND j.deleted_at IS NULL AND a.company_ban_suspended_at IS NOT NULL AND pe.status = 'suspended'`,
	`UPDATE applications a SET company_ban_suspended_at = NULL
	FROM job_postings j
	WHERE j.id = a.posting_id AND j.company_id = $1::uuid AND j.archived_by_company_ban
		AND j.deleted_at IS NULL AND a.company_ban_suspended_at IS NOT NULL AND $2::timestamptz IS NOT NULL`,
	`UPDATE job_postings
	SET status = 'published', archived_at = NULL, archived_by_company_ban = FALSE,
		keep_published_after_expiry = COALESCE(application_deadline <= ($2::timestamptz AT TIME ZONE 'UTC'), FALSE),
		updated_at = $2::timestamptz::timestamp
	WHERE company_id = $1::uuid AND deleted_at IS NULL AND status = 'archived' AND archived_by_company_ban`,
}
