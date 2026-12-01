package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// recordReachedIdentityReveals records the first pipeline event at which
// identity may be visible. The unique application key prevents policy changes
// or worker retries from hiding identity again.
func recordReachedIdentityReveals(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `INSERT INTO identity_reveal_records(id,candidate_id,revealed_by,application_id,stage_id)
		SELECT gen_random_uuid(),a.cand_id,j.company_id,a.id,se.stage_id
		FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
		JOIN pipeline_versions v ON v.id=pe.pipeline_version_id JOIN pipelines p ON p.id=v.pipeline_id
		WHERE p.anonymity_enabled AND p.identity_reveal_point='stage' AND p.reveal_stage_id=se.stage_id
			AND pe.status='active' AND se.status IN ('available','in_progress','pending_grading','held')
			AND se.available_at<=statement_timestamp()
		ON CONFLICT(application_id) DO NOTHING`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO identity_reveal_records(id,candidate_id,revealed_by,application_id)
		SELECT gen_random_uuid(),a.cand_id,j.company_id,a.id
		FROM applications a JOIN job_postings j ON j.id=a.posting_id
		JOIN pipeline_executions pe ON pe.application_id=a.id
		JOIN pipeline_versions v ON v.id=pe.pipeline_version_id JOIN pipelines p ON p.id=v.pipeline_id
		WHERE a.status='finalist' AND pe.status='completed' AND p.anonymity_enabled
			AND p.identity_reveal_point='finalist'
		ON CONFLICT(application_id) DO NOTHING`)
	return err
}

// AuditMaskedFinalistAccess records that a company viewed an identity-bearing
// finalist list while anonymity still required masking the selected candidates.
func (r *OfferRepository) AuditMaskedFinalistAccess(ctx context.Context, company, posting string, applicationIDs []string) error {
	if len(applicationIDs) == 0 {
		return nil
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO identity_access_audit(application_id,actor_company_id,access_point)
		SELECT a.id,j.company_id,'finalist_list'
		FROM applications a JOIN job_postings j ON j.id=a.posting_id
		JOIN pipelines p ON p.posting_id=j.id
		WHERE a.id::text=ANY($3::text[]) AND j.id=$2::uuid AND j.company_id=$1::uuid
			AND a.status IN ('finalist','rejected') AND p.anonymity_enabled AND NOT EXISTS(
				SELECT 1 FROM identity_reveal_records reveal
				WHERE reveal.application_id=a.id AND reveal.candidate_id=a.cand_id AND reveal.revealed_by=j.company_id)
		ON CONFLICT DO NOTHING`, company, posting, applicationIDs)
	return err
}
