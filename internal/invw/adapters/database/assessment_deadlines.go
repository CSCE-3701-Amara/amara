package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrAssessmentDeadlineConflict = errors.New("assessment deadline can no longer be extended")

type AssessmentDeadlineExtension struct {
	AttemptID               string
	CompanyID               string
	ActorID                 string
	NewDeadline             *time.Time
	AdditionalActiveSeconds int64
	Reason                  string
}

func (r *AssessmentRepository) ExtendDeadline(ctx context.Context, extension AssessmentDeadlineExtension) (json.RawMessage, error) {
	if extension.AdditionalActiveSeconds < 0 || extension.AdditionalActiveSeconds == 0 && extension.NewDeadline == nil || strings.TrimSpace(extension.Reason) == "" || len(extension.Reason) > 2000 {
		return nil, ErrAssessmentDeadlineConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var applicationID, stageName, jobTitle, candidateID, candidateEmail, status string
	var oldDeadline time.Time
	err = tx.QueryRow(ctx, `SELECT pe.application_id::text,s.name,j.title,a.candidate_id::text,c.email,a.status,a.deadline
		FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN pipeline_stages s ON s.id=se.stage_id
		JOIN applications ap ON ap.id=pe.application_id JOIN job_postings j ON j.id=ap.posting_id
		JOIN candidates c ON c.id=a.candidate_id WHERE a.id=$1::uuid AND j.company_id=$2::uuid
		FOR UPDATE OF a`, extension.AttemptID, extension.CompanyID).
		Scan(&applicationID, &stageName, &jobTitle, &candidateID, &candidateEmail, &status, &oldDeadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if status != "in_progress" || extension.AdditionalActiveSeconds <= 0 && extension.NewDeadline == nil {
		return nil, ErrAssessmentDeadlineConflict
	}
	var newDeadline time.Time
	err = tx.QueryRow(ctx, `UPDATE assessment_attempts SET deadline=greatest(
		deadline + make_interval(secs => $2::double precision),coalesce($3::timestamptz,deadline)),
		extension_history=extension_history||jsonb_build_array(jsonb_build_object(
			'oldDeadline',deadline,'requestedDeadline',$3::timestamptz,'additionalActiveSeconds',$2,
			'newDeadline',greatest(deadline+make_interval(secs => $2::double precision),coalesce($3::timestamptz,deadline)),
			'actorId',$4::uuid,'changedAt',statement_timestamp(),'reason',$5::text))
		WHERE id=$1::uuid AND status='in_progress' AND started_at IS NOT NULL AND submitted_at IS NULL
		AND deadline>statement_timestamp() AND ($2>0 OR ($3::timestamptz IS NOT NULL AND $3::timestamptz>deadline))
		RETURNING deadline`, extension.AttemptID, extension.AdditionalActiveSeconds, extension.NewDeadline, extension.ActorID, extension.Reason).Scan(&newDeadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrAssessmentDeadlineConflict
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE assessment_instances SET deadline=$2::timestamptz AT TIME ZONE 'UTC'
		WHERE id=(SELECT instance_id FROM assessment_attempts WHERE id=$1::uuid)`, extension.AttemptID, newDeadline); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
		VALUES('candidate',$1::uuid,'assessment.deadline_extended:'||$2::text||':'||$3::text,'assessment.deadline_extended',
		'Your assessment deadline has changed',$4::text,$5::text,jsonb_build_object('factLabel','New due date','factValue',$6::text,'detail',$7::text),
		$2::uuid,$3::text,NULLIF(btrim($8::text),''),'Assessment deadline extended',CASE WHEN $8::text IS NULL OR btrim($8::text)='' THEN 'skipped' ELSE 'pending' END,
		CASE WHEN $8::text IS NULL OR btrim($8::text)='' THEN NULL ELSE statement_timestamp() END) ON CONFLICT(event_key) DO NOTHING`,
		candidateID, extension.AttemptID, newDeadline.UTC().Format(time.RFC3339Nano),
		"The hiring team has extended your assessment deadline for "+jobTitle+".",
		"/candidate/applications/"+applicationID+"/progress", newDeadline.UTC().Format("Mon, 02 Jan 2006 03:04 PM UTC"), stageName,
		candidateEmail); err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object('attemptId',a.id,'applicationId',pe.application_id,
		'stageId',se.stage_id,'status',a.status,'startedAt',a.started_at,'deadline',a.deadline,
		'extensionHistory',a.extension_history)
		FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id WHERE a.id=$1::uuid`, extension.AttemptID).Scan(&result)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *AssessmentRepository) ListInstancesForCompany(ctx context.Context, company, application string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object(
		'id',i.id,'attemptId',a.id,'applicationId',app.id,'stageId',i.stage_id,'stageName',s.name,
		'anonymousIdentifier',pe.anonymous_identifier,'status',coalesce(a.status,i.status),
		'startedAt',a.started_at,'deadline',a.deadline,'extensionHistory',coalesce(a.extension_history,'[]'::jsonb))
		ORDER BY a.deadline,i.id) FILTER (WHERE i.id IS NOT NULL),'[]'::jsonb)
		FROM applications app JOIN job_postings j ON j.id=app.posting_id
		LEFT JOIN pipeline_executions pe ON pe.application_id=app.id
		LEFT JOIN assessment_instances i ON i.application_id=app.id
		LEFT JOIN assessment_attempts a ON a.instance_id=i.id
		LEFT JOIN pipeline_stages s ON s.id=i.stage_id
		WHERE app.id=$2::uuid AND j.company_id=$1::uuid`, company, application).Scan(&result)
	return result, err
}

// ListCompanyAssessmentInstances returns a company-scoped, offset-paginated
// view of assessment stages. The optional application filter supports direct
// links from deadline notifications without requiring managers to know an ID
// before opening the page.
func (r *AssessmentRepository) ListCompanyAssessmentInstances(ctx context.Context, company, application string, limit, offset int) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `
		WITH filtered AS MATERIALIZED (
			SELECT i.id, a.id AS attempt_id, app.id AS application_id, i.stage_id,
				s.name AS stage_name, pe.anonymous_identifier,
				coalesce(a.status, i.status) AS status, a.started_at, a.deadline,
				coalesce(a.extension_history, '[]'::jsonb) AS extension_history,
				j.title AS job_title
			FROM assessment_instances i
			JOIN applications app ON app.id = i.application_id
			JOIN job_postings j ON j.id = app.posting_id
			LEFT JOIN assessment_attempts a ON a.instance_id = i.id
			LEFT JOIN stage_executions se ON se.id = a.stage_execution_id
			LEFT JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id AND pe.application_id = app.id
			LEFT JOIN pipeline_stages s ON s.id = i.stage_id
			WHERE j.company_id = $1::uuid AND ($2::text = '' OR app.id::text = $2)
		), page AS (
			SELECT * FROM filtered
			ORDER BY deadline NULLS LAST, application_id, stage_id, id
			LIMIT $3 OFFSET $4
		)
		SELECT jsonb_build_object(
			'data', coalesce((
				SELECT jsonb_agg(jsonb_build_object(
					'id', id, 'attemptId', attempt_id, 'applicationId', application_id,
					'stageId', stage_id, 'stageName', stage_name,
					'anonymousIdentifier', anonymous_identifier, 'status', status,
					'startedAt', started_at, 'deadline', deadline,
					'extensionHistory', extension_history, 'jobTitle', job_title
				) ORDER BY deadline NULLS LAST, application_id, stage_id, id)
				FROM page
			), '[]'::jsonb),
			'pagination', jsonb_build_object(
				'limit', $3, 'offset', $4, 'total', (SELECT count(*) FROM filtered)
			)
		)`, company, application, limit, offset).Scan(&result)
	return result, err
}
