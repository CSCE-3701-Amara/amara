package database

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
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
	StageGraders        []HumanGradingReviewer  `json:"stageGraders"`
	AssignedToManager   bool                    `json:"assignedToManager"`
}
type HumanGradingReviewer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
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

// SaveQuestionReviewEvidence persists one grader's assigned answers and only
// finalizes the attempt after every human-reviewed question has evidence.
func (r *AssessmentRepository) SaveQuestionReviewEvidence(ctx context.Context, attempt, company, accountType, accountID string, evidence []QuestionEvidence) error {
	if attempt == "" || company == "" || accountID == "" || (accountType != "company" && accountType != "interviewer") || len(evidence) == 0 {
		return ErrAssessmentConflict
	}
	seen := make(map[string]struct{}, len(evidence))
	for _, item := range evidence {
		if item.QuestionID == "" || item.PassedCases != nil || item.TotalCases != nil || len(item.TestCaseRuntimesMs) > 0 ||
			(item.Score != nil && (*item.Score < 0 || *item.Score > 100)) {
			return ErrAssessmentConflict
		}
		if _, duplicate := seen[item.QuestionID]; duplicate {
			return ErrAssessmentConflict
		}
		seen[item.QuestionID] = struct{}{}
	}
	evidence = slices.Clone(evidence)
	slices.SortFunc(evidence, func(a, b QuestionEvidence) int { return strings.Compare(a.QuestionID, b.QuestionID) })
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `SELECT app.id FROM assessment_attempts a
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
		WHERE a.id=$1::uuid AND j.company_id=$2::uuid AND a.submitted_at IS NOT NULL
			AND (pe.status='active' OR se.status IN ('passed','rejected'))
		FOR NO KEY UPDATE OF app`, attempt, company).Scan(new(string)); err != nil {
		if err == pgx.ErrNoRows {
			return ErrAssessmentConflict
		}
		return err
	}
	var currentStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM assessment_attempts WHERE id=$1::uuid FOR UPDATE`, attempt).Scan(&currentStatus); err != nil {
		return err
	}
	if currentStatus == "scored" {
		var unchanged bool
		err := tx.QueryRow(ctx, `SELECT count(*)=jsonb_array_length($5::jsonb)
			FROM jsonb_array_elements($5::jsonb) item
			JOIN assessment_question_review_results result ON result.question_id::text=item->>'questionId'
				AND result.evidence=item
			WHERE result.attempt_id=$1::uuid AND result.company_id=$2::uuid
				AND result.grader_account_type=$3 AND result.grader_account_id=$4::uuid`,
			attempt, company, accountType, accountID, evidence).Scan(&unchanged)
		if err != nil {
			return err
		}
		if !unchanged {
			return ErrAssessmentConflict
		}
		return tx.Commit(ctx)
	}
	if currentStatus != "submitted" && currentStatus != "pending_grading" {
		return ErrAssessmentConflict
	}
	for _, item := range evidence {
		encoded, err := json.Marshal(item)
		if err != nil {
			return err
		}
		var saved bool
		err = tx.QueryRow(ctx, `INSERT INTO assessment_question_review_results(
			attempt_id,question_id,company_id,grader_account_type,grader_account_id,evidence)
		SELECT a.id,q.id,j.company_id,$5,$6::uuid,$4::jsonb
		FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
		CROSS JOIN LATERAL (`+snapshotQuestions+`) q
		LEFT JOIN assessment_question_review_assignments assignment ON assignment.attempt_id=a.id AND assignment.question_id=q.id AND assignment.company_id=j.company_id
		LEFT JOIN assessment_review_assignments legacy ON legacy.attempt_id=a.id AND legacy.company_id=j.company_id
		WHERE a.id=$1::uuid AND j.company_id=$2::uuid AND a.status IN ('submitted','pending_grading')
			AND q.id=$3::uuid AND (q.question->>'format' IN ('short_text','long_text','video') OR
				((`+behavioralQuestion+`) AND q.question->>'format'='multiple_choice') OR
				(q.question->>'format'='multiple_choice' AND coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
			AND ((`+behavioralQuestion+`) = (NOT ($4::jsonb ? 'score'))
				AND ((`+behavioralQuestion+`) IS NOT TRUE OR nullif(btrim($4::jsonb->>'notes'),'') IS NOT NULL)
				AND ((`+behavioralQuestion+`) OR jsonb_typeof($4::jsonb->'score')='number')
			AND NOT ($4::jsonb ? 'passedCases') AND NOT ($4::jsonb ? 'totalCases') AND NOT ($4::jsonb ? 'testCaseRuntimesMs'))
			AND CASE WHEN $5='company' THEN
				(CASE WHEN assignment.attempt_id IS NOT NULL THEN assignment.interviewer_id IS NULL ELSE legacy.interviewer_id IS NULL END)
			ELSE CASE WHEN assignment.attempt_id IS NOT NULL THEN assignment.interviewer_id=$6::uuid ELSE legacy.interviewer_id=$6::uuid END END
			AND ($5<>'interviewer' OR EXISTS (SELECT 1 FROM interviewers active_reviewer WHERE active_reviewer.id=$6::uuid
				AND active_reviewer.company_id=j.company_id AND active_reviewer.account_status='active'
				AND active_reviewer.deleted_at IS NULL AND active_reviewer.deactivated_at IS NULL))
		ON CONFLICT(attempt_id,question_id) DO UPDATE SET evidence=EXCLUDED.evidence
		WHERE assessment_question_review_results.company_id=EXCLUDED.company_id
			AND assessment_question_review_results.grader_account_type=EXCLUDED.grader_account_type
			AND assessment_question_review_results.grader_account_id=EXCLUDED.grader_account_id
			AND assessment_question_review_results.evidence=EXCLUDED.evidence
		RETURNING TRUE`, attempt, company, item.QuestionID, encoded, accountType, accountID).Scan(&saved)
		if err != nil {
			if err == pgx.ErrNoRows {
				return ErrAssessmentConflict
			}
			return err
		}
	}
	var raw []byte
	var complete, hasCode bool
	err = tx.QueryRow(ctx, `WITH questions AS (
		SELECT q.id,q.module_ordinal,q.question_ordinal FROM assessment_attempts a
		CROSS JOIN LATERAL (`+snapshotQuestions+`) q WHERE a.id=$1::uuid
		AND (q.question->>'format' IN ('short_text','long_text','video') OR
			((`+behavioralQuestion+`) AND q.question->>'format'='multiple_choice') OR
			(q.question->>'format'='multiple_choice' AND coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
	)
	SELECT coalesce(jsonb_agg(result.evidence ORDER BY questions.module_ordinal,questions.question_ordinal), '[]'::jsonb),
		count(result.question_id)=count(*),
		EXISTS(SELECT 1 FROM assessment_attempts a CROSS JOIN LATERAL (`+snapshotQuestions+`) q
			WHERE a.id=$1::uuid AND q.question->>'format'='code')
	FROM questions LEFT JOIN assessment_question_review_results result
		ON result.attempt_id=$1::uuid AND result.question_id=questions.id AND result.company_id=$2::uuid`, attempt, company).
		Scan(&raw, &complete, &hasCode)
	if err != nil {
		return err
	}
	if !complete {
		return tx.Commit(ctx)
	}
	var nonCodeEvidence []QuestionEvidence
	if err := json.Unmarshal(raw, &nonCodeEvidence); err != nil {
		return err
	}
	// Mixed code stages also need trusted scores for keyed multiple-choice items.
	rows, err := tx.Query(ctx, `SELECT q.id::text,q.question,a.saved_responses->q.id::text
		FROM assessment_attempts a CROSS JOIN LATERAL (`+snapshotQuestions+`) q
		WHERE a.id=$1::uuid AND q.question->>'format'='multiple_choice'
			AND coalesce(jsonb_array_length(q.question->'correct_options'),0)>0
			AND NOT (`+behavioralQuestion+`) ORDER BY q.module_ordinal,q.question_ordinal`, attempt)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item objectiveItem
		if err := rows.Scan(&item.ID, &item.Question, &item.Response); err != nil {
			rows.Close()
			return err
		}
		var q objectiveQuestion
		var chosen []int
		if err := json.Unmarshal(item.Question, &q); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(item.Response, &chosen); err != nil {
			chosen = []int{}
		}
		slices.Sort(chosen)
		key := slices.Clone(q.CorrectOptions)
		slices.Sort(key)
		score := 0
		if slices.Equal(chosen, key) {
			score = 100
		}
		nonCodeEvidence = append(nonCodeEvidence, QuestionEvidence{QuestionID: item.ID, Score: &score})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if hasCode {
		encoded, err := json.Marshal(nonCodeEvidence)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE assessment_attempts SET non_code_evidence=$2::jsonb
			WHERE id=$1::uuid AND status IN ('submitted','pending_grading')
				AND (non_code_evidence IS NULL OR non_code_evidence=$2::jsonb)`, attempt, encoded)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrAssessmentConflict
		}
		return tx.Commit(ctx)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return r.finalizeEvidence(ctx, attempt, company, "", nonCodeEvidence, nil)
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
 WHERE j.company_id::text=$1 AND a.submitted_at IS NOT NULL AND a.status IN ('submitted','pending_grading')
		AND ($2='' OR EXISTS (SELECT 1 FROM interviewers active_reviewer WHERE active_reviewer.id::text=$2
			AND active_reviewer.company_id=j.company_id AND active_reviewer.account_status='active'
			AND active_reviewer.deleted_at IS NULL AND active_reviewer.deactivated_at IS NULL))
		AND ($2='' OR EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q
			LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=q.id AND qra.company_id=j.company_id
			LEFT JOIN assessment_review_assignments legacy ON legacy.attempt_id=a.id AND legacy.company_id=j.company_id
			WHERE q.question->>'format' IN ('short_text','long_text','video','multiple_choice')
				AND ((`+behavioralQuestion+`) OR q.question->>'format' IN ('short_text','long_text','video') OR coalesce(jsonb_array_length(q.question->'correct_options'),0)=0)
				AND NOT EXISTS (SELECT 1 FROM assessment_question_review_results qr WHERE qr.attempt_id=a.id AND qr.question_id=q.id)
				AND CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$2 ELSE legacy.interviewer_id::text=$2 END))
		AND (a.non_code_evidence IS NULL OR NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format'='code'))
		AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' IN ('short_text','long_text','video','multiple_choice') AND ( (`+behavioralQuestion+`) OR q.question->>'format' IN ('short_text','long_text','video') OR coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
	 AND NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' NOT IN ('short_text','long_text','video','multiple_choice','code'))
 GROUP BY a.id
), page AS (SELECT * FROM eligible ORDER BY id LIMIT $3 OFFSET $4)
SELECT a.id::text,q.id::text,pe.anonymous_identifier::text,q.question->>'prompt',coalesce(q.question->>'competency',''),coalesce(q.question->>'reviewer_guidance',''),coalesce(q.question->'evaluation_criteria','[]'::jsonb),q.question->'options',
 coalesce(a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','rubric'],'[]'::jsonb),
 coalesce((SELECT jsonb_agg(jsonb_build_object('id',grader.id,'name',grader.name) ORDER BY grader.name)
   FROM assessment_stage_graders sg JOIN interviewers grader ON grader.id=sg.interviewer_id
   WHERE sg.stage_id=se.stage_id AND grader.account_status='active' AND grader.deleted_at IS NULL AND grader.deactivated_at IS NULL), '[]'::jsonb),
 (`+behavioralQuestion+`),a.saved_responses->q.id::text,
	coalesce(nullif(q.question->>'points','')::numeric,100)::int, NULL::int,'pending',page.total,
	CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text ELSE ra.interviewer_id::text END,reviewer.name,
	(qra.attempt_id IS NOT NULL AND qra.interviewer_id IS NULL)
FROM page JOIN assessment_attempts a ON a.id=page.id
CROSS JOIN LATERAL (`+snapshotQuestions+`) q
JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=q.id AND qra.company_id=j.company_id
LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=j.company_id
LEFT JOIN interviewers reviewer ON reviewer.id=CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id ELSE ra.interviewer_id END
WHERE j.company_id::text=$1 AND ($2='' OR CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$2 ELSE ra.interviewer_id::text=$2 END)
 AND q.question->>'format' IN ('short_text','long_text','video','multiple_choice')
 AND ((`+behavioralQuestion+`) OR q.question->>'format' IN ('short_text','long_text','video') OR coalesce(jsonb_array_length(q.question->'correct_options'),0)=0)
 AND NOT EXISTS (SELECT 1 FROM assessment_question_review_results qr WHERE qr.attempt_id=a.id AND qr.question_id=q.id)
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
		if err := rows.Scan(&item.AttemptID, &item.QuestionID, &item.AnonymousIdentifier, &item.Prompt, &item.Competency, &item.ReviewerGuidance, &item.EvaluationCriteria, &item.Options, &item.Rubric, &item.StageGraders, &item.Qualitative, &item.Response, &item.MaxPoints, &item.EarnedPoints, &item.GradingStatus, &total, &reviewerID, &reviewerName, &item.AssignedToManager); err != nil {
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
 AND EXISTS (SELECT 1 FROM assessment_stage_graders sg WHERE sg.stage_id=se.stage_id AND sg.interviewer_id=$3::uuid)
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

func (r *AssessmentRepository) AssignHumanQuestionGrader(ctx context.Context, company, attempt, question, reviewer string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO assessment_question_review_assignments(
		attempt_id,question_id,company_id,interviewer_id,assigned_by_company_id)
	SELECT a.id,q.id,j.company_id,NULLIF($4,'')::uuid,j.company_id
	FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id
	JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
	JOIN applications app ON app.id=pe.application_id JOIN job_postings j ON j.id=app.posting_id
	CROSS JOIN LATERAL (`+snapshotQuestions+`) q
	WHERE a.id=$1::uuid AND q.id=$3::uuid AND j.company_id=$2::uuid
		AND a.submitted_at IS NOT NULL AND a.status IN ('submitted','pending_grading')
		AND (q.question->>'format' IN ('short_text','long_text','video') OR
			((`+behavioralQuestion+`) AND q.question->>'format'='multiple_choice') OR
			(q.question->>'format'='multiple_choice' AND coalesce(jsonb_array_length(q.question->'correct_options'),0)=0))
		AND ($4='' OR EXISTS (
			SELECT 1 FROM interviewers i JOIN assessment_stage_graders g ON g.interviewer_id=i.id
			WHERE i.id::text=$4 AND i.company_id=j.company_id AND i.account_status='active'
				AND i.deleted_at IS NULL AND i.deactivated_at IS NULL AND g.stage_id=se.stage_id))
	ON CONFLICT(attempt_id,question_id) DO UPDATE SET interviewer_id=EXCLUDED.interviewer_id,
		assigned_by_company_id=EXCLUDED.assigned_by_company_id,assigned_at=statement_timestamp()
	WHERE assessment_question_review_assignments.company_id=EXCLUDED.company_id`,
		attempt, company, question, reviewer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentConflict
	}
	return nil
}

func (r *AssessmentRepository) UnassignHumanQuestionGrader(ctx context.Context, company, attempt, question string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM assessment_question_review_assignments
		WHERE attempt_id=$1::uuid AND question_id=$2::uuid AND company_id=$3::uuid`, attempt, question, company)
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
