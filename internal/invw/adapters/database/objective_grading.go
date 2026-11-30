package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

type objectiveItem struct {
	ID       string          `json:"id"`
	Question json.RawMessage `json:"question"`
	Response json.RawMessage `json:"response"`
}
type objectiveQuestion struct {
	Format         string `json:"format"`
	CorrectOptions []int  `json:"correct_options"`
}

// GradeNextObjectiveAttempt scores only published, keyed multiple-choice questions.
// Human-reviewed behavioral questions are never claimed by this worker.
func (r *AssessmentRepository) GradeNextObjectiveAttempt(ctx context.Context) (bool, error) {
	var attempt string
	var items []objectiveItem
	err := r.pool.QueryRow(ctx, `WITH candidate AS (
 SELECT a.id FROM assessment_attempts a WHERE a.status='pending_grading' AND a.submitted_at IS NOT NULL
 AND (a.code_grading_retry_at IS NULL OR a.code_grading_retry_at<=statement_timestamp())
 AND EXISTS(SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format'='multiple_choice' AND jsonb_array_length(coalesce(q.question->'correct_options','[]'))>0)
 AND NOT EXISTS(SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format'<>'multiple_choice' OR jsonb_array_length(coalesce(q.question->'correct_options','[]'))=0)
 AND NOT EXISTS(SELECT 1 FROM (`+snapshotQuestions+`) q WHERE `+behavioralQuestion+`)
 ORDER BY a.submitted_at,a.id LIMIT 1 FOR UPDATE SKIP LOCKED
) UPDATE assessment_attempts a SET code_grading_retry_at=statement_timestamp()+interval '1 minute' FROM candidate c WHERE a.id=c.id
 RETURNING a.id::text, (SELECT jsonb_agg(jsonb_build_object('id',q.id,'question',q.question,'response',a.saved_responses->q.id::text) ORDER BY q.module_ordinal,q.question_ordinal) FROM (`+snapshotQuestions+`) q)
 `).Scan(&attempt, &items)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	evidence := make([]QuestionEvidence, 0, len(items))
	for _, item := range items {
		var q objectiveQuestion
		var chosen []int
		if err := json.Unmarshal(item.Question, &q); err != nil {
			return true, fmt.Errorf("decode objective question: %w", err)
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
		evidence = append(evidence, QuestionEvidence{QuestionID: item.ID, Score: &score})
	}
	if err := r.FinalizeEvidence(ctx, attempt, "", evidence); err != nil {
		return true, fmt.Errorf("finalize objective grading for attempt %s: %w", attempt, err)
	}
	return true, nil
}
