package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// SaveRecording stores the recording and attaches it to the answer atomically.
func (r *AssessmentRepository) SaveRecording(ctx context.Context, candidate, attempt, question, kind string, content []byte) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var id string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM assessment_attempts WHERE id=$1::uuid AND candidate_id=$2::uuid AND status='in_progress' AND deadline>clock_timestamp() FOR UPDATE`, attempt, candidate).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrAssessmentConflict
		}
		return "", err
	}
	err = tx.QueryRow(ctx, `
 INSERT INTO assessment_recordings(attempt_id,question_id,content_type,content)
 SELECT a.id,$3::uuid,$4,$5 FROM assessment_attempts a
 WHERE a.id=$2::uuid AND a.candidate_id=$1::uuid AND a.status='in_progress'
 AND a.deadline>clock_timestamp()
 AND EXISTS(SELECT 1 FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id WHERE se.id=a.stage_execution_id AND pe.status='active' AND se.status IN ('available','in_progress'))
 AND EXISTS(SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.id=$3::uuid AND q.question->>'format'='video')
 ON CONFLICT(attempt_id,question_id) DO UPDATE SET content_type=EXCLUDED.content_type,content=EXCLUDED.content,created_at=now()
 RETURNING id::text`, candidate, attempt, question, kind, content).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAssessmentConflict
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE assessment_attempts SET saved_responses=jsonb_set(saved_responses,ARRAY[$2::text],jsonb_build_object('videoUrl',$3::text)) WHERE id=$1::uuid`, attempt, question, "/v1/assessment-recordings/"+id); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (r *AssessmentRepository) Recording(ctx context.Context, account, company, id string) ([]byte, string, error) {
	var content []byte
	var kind string
	err := r.pool.QueryRow(ctx, `SELECT r.content,r.content_type FROM assessment_recordings r JOIN assessment_attempts a ON a.id=r.attempt_id JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
 WHERE r.id=$1::uuid AND (a.candidate_id::text=$2 OR ($3<>'' AND j.company_id::text=$3))`, id, account, company).Scan(&content, &kind)
	return content, kind, err
}

func (r *AssessmentRepository) AssignedRecording(ctx context.Context, reviewer, company, id string) ([]byte, string, error) {
	var content []byte
	var kind string
	err := r.pool.QueryRow(ctx, `SELECT r.content,r.content_type
FROM assessment_recordings r
JOIN assessment_attempts a ON a.id=r.attempt_id
JOIN stage_executions se ON se.id=a.stage_execution_id
JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
JOIN applications app ON app.id=pe.application_id
JOIN job_postings j ON j.id=app.posting_id
JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=j.company_id
WHERE r.id=$1::uuid AND j.company_id=$2::uuid AND ra.interviewer_id=$3::uuid`, id, company, reviewer).Scan(&content, &kind)
	return content, kind, err
}
