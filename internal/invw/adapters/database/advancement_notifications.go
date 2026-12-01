package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func enqueueAdvancementNotices(ctx context.Context, tx pgx.Tx, executionID, sourceStageID string) error {
	_, err := tx.Exec(ctx, `WITH links AS (
		SELECT from_stage_id source,to_stage_id target FROM stage_transitions WHERE pipeline_version_id=(
			SELECT pipeline_version_id FROM pipeline_executions WHERE id=$1::uuid)
		UNION ALL
		SELECT current.id,next.id FROM pipeline_stages current JOIN pipeline_stages next
			ON next.version_id=current.version_id AND next.stage_order=current.stage_order+1
		WHERE current.version_id=(SELECT pipeline_version_id FROM pipeline_executions WHERE id=$1::uuid)
			AND NOT EXISTS (SELECT 1 FROM stage_transitions WHERE pipeline_version_id=current.version_id)
	), notices AS (
		SELECT a.cand_id account_id,c.email email,
			'pipeline.advanced:'||pe.id::text||':'||se.stage_id::text event_key,
			'pipeline.advanced'::text event_type,'You advanced to the next stage'::text title,
			'You have advanced to '||s.name||' for '||j.title||'. Open your application to review the next step.'::text body,
			'/candidate/applications/'||a.id::text||'/progress' action_url,
			'Next stage'::text fact_label,s.name fact_value,j.title detail,se.id resource_id,se.stage_id::text revision
		FROM pipeline_executions pe JOIN applications a ON a.id=pe.application_id
		JOIN candidates c ON c.id=a.cand_id JOIN job_postings j ON j.id=a.posting_id
		JOIN stage_executions se ON se.pipeline_execution_id=pe.id AND se.status='available'
		JOIN pipeline_stages s ON s.id=se.stage_id
		JOIN links ON links.target=se.stage_id AND links.source=$2::uuid
		WHERE pe.id=$1::uuid AND pe.status='active' AND se.available_at<=statement_timestamp()
		UNION ALL
		SELECT a.cand_id,c.email,'pipeline.finalist:'||pe.id::text,'pipeline.finalist',
			'You are a finalist','You have completed the hiring pipeline for '||j.title||' and are now a finalist.',
			'/candidate/applications/'||a.id::text||'/progress','Application status','Finalist',j.title,pe.id,'finalist'
		FROM pipeline_executions pe JOIN applications a ON a.id=pe.application_id
		JOIN candidates c ON c.id=a.cand_id JOIN job_postings j ON j.id=a.posting_id
		WHERE pe.id=$1::uuid AND pe.status='completed' AND a.status='finalist'
	)
	INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,
		resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
	SELECT 'candidate',account_id,event_key,event_type,title,body,action_url,
		jsonb_build_object('factLabel',fact_label,'factValue',fact_value,'detail',detail),resource_id,revision,
		NULLIF(btrim(email),''),title,
		CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
		CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
	FROM notices ON CONFLICT(event_key) DO NOTHING`, executionID, sourceStageID)
	return err
}
