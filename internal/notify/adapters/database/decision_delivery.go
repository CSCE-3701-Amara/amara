package database

const failedDecisionEmailSQL = `
WITH decisions AS (
	SELECT n.id,n.title,n.event_type,j.company_id,j.title AS posting_title,
		a.id AS application_id,offer.id AS offer_id
	FROM notifications n
	LEFT JOIN stage_executions se ON n.event_type='pipeline.advanced'
		AND se.id=n.resource_id
	LEFT JOIN assessment_results ar ON n.event_type='assessment.feedback.released' AND ar.id=n.resource_id
	LEFT JOIN assessment_attempts aa ON aa.id=ar.attempt_id
	LEFT JOIN stage_executions assessed ON assessed.id=aa.stage_execution_id
	LEFT JOIN pipeline_executions pe ON pe.id=coalesce(se.pipeline_execution_id,assessed.pipeline_execution_id,
		CASE WHEN n.event_type IN ('pipeline.finalist','pipeline.rejection_feedback.released') THEN n.resource_id END)
	LEFT JOIN offers offer ON n.event_type IN ('offer.created','offer.response','offer.expired','offer.withdrawn','offer.extended')
		AND offer.id=n.resource_id
	JOIN applications a ON a.id=coalesce(pe.application_id,offer.application_id)
	JOIN job_postings j ON j.id=a.posting_id
	WHERE n.email_status='failed' AND n.voided_at IS NULL
		AND (n.account_type='candidate' OR (n.account_type='company' AND n.account_id=j.company_id AND offer.id IS NOT NULL))
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id)
SELECT 'company',company_id,'decision-email-failed:'||id::text,'notification.decision_email_failed',
	'Decision email could not be delivered',
	'The email for “'||title||'” on '||posting_title||' could not be delivered after three attempts. The original notification is available in the recipient’s inbox.',
	CASE WHEN offer_id IS NOT NULL THEN '/employer/offers/'||offer_id::text
		ELSE '/employer/applications/'||application_id::text||'/scorecard' END,
	jsonb_build_object('applicationId',application_id,'decisionEventType',event_type),id
FROM decisions
ON CONFLICT(event_key) DO NOTHING`
