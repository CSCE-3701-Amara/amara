package database

import (
	"context"
	"encoding/json"
	"fmt"
)

type HumanGradingSubmission struct {
	ID                  string                  `json:"id"`
	AttemptID           string                  `json:"attemptId"`
	QuestionID          string                  `json:"questionId"`
	AnonymousIdentifier string                  `json:"anonymousIdentifier"`
	Prompt              string                  `json:"prompt"`
	Competency          string                  `json:"competency,omitempty"`
	ReviewerGuidance    string                  `json:"reviewerGuidance,omitempty"`
	EvaluationCriteria  []string                `json:"evaluationCriteria,omitempty"`
	Options             []string                `json:"options,omitempty"`
	Rubric              []HumanGradingCriterion `json:"rubric,omitempty"`
	Qualitative         bool                    `json:"qualitative"`
	Response            json.RawMessage         `json:"response"`
	MaxPoints           int                     `json:"maxPoints"`
	EarnedPoints        *int                    `json:"earnedPoints,omitempty"`
	GradingStatus       string                  `json:"gradingStatus"`
	GradedAt            *string                 `json:"gradedAt,omitempty"`
	ReviewerID          *string                 `json:"reviewerId,omitempty"`
	ReviewerName        *string                 `json:"reviewerName,omitempty"`
}
type HumanGradingCriterion struct {
	Description string `json:"description"`
	Amara       string `json:"amara"`
}
type HumanGradingPage struct {
	Data       []HumanGradingSubmission `json:"data"`
	Pagination struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
		Total  int `json:"total"`
	} `json:"pagination"`
}

func (r *AssessmentRepository) PendingHumanGrading(ctx context.Context, company, reviewer string, limit, offset int) (HumanGradingPage, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.pool.Query(ctx, `WITH eligible AS (
 SELECT a.id, count(*) OVER() total
 FROM assessment_attempts a
 JOIN stage_executions se ON se.id=a.stage_execution_id
 JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications app ON app.id=pe.application_id
 JOIN job_postings j ON j.id=app.posting_id
 LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=j.company_id
 WHERE j.company_id::text=$1 AND a.submitted_at IS NOT NULL AND a.status IN ('submitted','pending_grading')
		AND ($2='' OR ra.interviewer_id::text=$2)
		AND (a.non_code_evidence IS NULL OR NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format'='code'))
		AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' IN ('short_text','long_text','video','multiple_choice') AND ( (`+behavioralQuestion+`) OR q.question->>'format' IN ('short_text','long_text','video') OR coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
	 AND NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' NOT IN ('short_text','long_text','video','multiple_choice','code'))
 GROUP BY a.id
), page AS (SELECT * FROM eligible ORDER BY id LIMIT $3 OFFSET $4)
SELECT a.id::text,q.id::text,pe.anonymous_identifier::text,q.question->>'prompt',coalesce(q.question->>'competency',''),coalesce(q.question->>'reviewer_guidance',''),coalesce(q.question->'evaluation_criteria','[]'::jsonb),q.question->'options',
 coalesce(a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','rubric'],'[]'::jsonb),
 (`+behavioralQuestion+`),a.saved_responses->q.id::text,
 coalesce(nullif(q.question->>'points','')::numeric,100)::int, NULL::int,'pending',page.total,ra.interviewer_id::text,reviewer.name
FROM page JOIN assessment_attempts a ON a.id=page.id
CROSS JOIN LATERAL (`+snapshotQuestions+`) q
JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=j.company_id
LEFT JOIN interviewers reviewer ON reviewer.id=ra.interviewer_id
WHERE j.company_id::text=$1 AND ($2='' OR ra.interviewer_id::text=$2)
 AND q.question->>'format' IN ('short_text','long_text','video','multiple_choice')
ORDER BY a.submitted_at,q.module_ordinal,q.question_ordinal`, company, reviewer, limit, offset)
	if err != nil {
		return HumanGradingPage{}, fmt.Errorf("list human grading queue: %w", err)
	}
	defer rows.Close()
	page := HumanGradingPage{Data: make([]HumanGradingSubmission, 0)}
	page.Pagination.Limit = limit
	page.Pagination.Offset = offset
	for rows.Next() {
		var item HumanGradingSubmission
		var total int
		var reviewerID, reviewerName *string
		if err := rows.Scan(&item.AttemptID, &item.QuestionID, &item.AnonymousIdentifier, &item.Prompt, &item.Competency, &item.ReviewerGuidance, &item.EvaluationCriteria, &item.Options, &item.Rubric, &item.Qualitative, &item.Response, &item.MaxPoints, &item.EarnedPoints, &item.GradingStatus, &total, &reviewerID, &reviewerName); err != nil {
			return HumanGradingPage{}, err
		}
		item.ReviewerID, item.ReviewerName = reviewerID, reviewerName
		item.ID = item.AttemptID + ":" + item.QuestionID
		page.Data = append(page.Data, item)
		page.Pagination.Total = total
	}
	return page, rows.Err()
}

func (r *AssessmentRepository) AssignHumanGrader(ctx context.Context, company, attempt, reviewer string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO assessment_review_assignments(attempt_id,company_id,interviewer_id,assigned_by_company_id)
 SELECT a.id,j.company_id,i.id,j.company_id FROM assessment_attempts a
 JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
 JOIN interviewers i ON i.id=$3::uuid AND i.company_id=j.company_id AND i.account_status='active'
 WHERE a.id=$1::uuid AND j.company_id=$2::uuid AND a.submitted_at IS NOT NULL AND a.status IN ('submitted','pending_grading')
 AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' IN ('short_text','long_text','video') OR ((`+behavioralQuestion+`) AND q.question->>'format'='multiple_choice') OR (q.question->>'format'='multiple_choice' AND coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
 AND NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' NOT IN ('short_text','long_text','video','multiple_choice','code'))
 ON CONFLICT (attempt_id) DO UPDATE SET interviewer_id=EXCLUDED.interviewer_id,assigned_at=statement_timestamp()
 WHERE assessment_review_assignments.company_id=EXCLUDED.company_id`, attempt, company, reviewer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentConflict
	}
	return nil
}

func (r *AssessmentRepository) UnassignHumanGrader(ctx context.Context, company, attempt string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM assessment_review_assignments WHERE attempt_id=$1::uuid AND company_id=$2::uuid`, attempt, company)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentConflict
	}
	return nil
}
