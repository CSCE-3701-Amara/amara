package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	anadomain "github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	invwdomain "github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/jackc/pgx/v5"
)

type CodeRunner interface {
	RunGradingCase(ctx context.Context, language, source, input string) (invwdomain.CodeGradingResult, error)
}

type submittedCodeAnalytics struct {
	Scorecard anadomain.TechnicalScorecard
	Execution anadomain.ExecutionMetrics
	Lease     time.Time
}

type codeGradingQuestion struct {
	Legacy   bool
	ID       string
	Question invwdomain.Question
	Response struct {
		Code     string
		Language string
	}
}

// SaveMixedEvidence records the complete non-code portion of a mixed attempt.
// Once accepted it is immutable, so a worker can safely combine it with runs
// made outside the database transaction.
func (r *AssessmentRepository) SaveMixedEvidence(ctx context.Context, attempt, company string, evidence []QuestionEvidence) error {
	return r.saveMixedEvidence(ctx, attempt, company, "", evidence)
}

func (r *AssessmentRepository) SaveAssignedMixedEvidence(ctx context.Context, attempt, company, reviewer string, evidence []QuestionEvidence) error {
	if reviewer == "" {
		return ErrAssessmentConflict
	}
	return r.saveMixedEvidence(ctx, attempt, company, reviewer, evidence)
}

func (r *AssessmentRepository) saveMixedEvidence(ctx context.Context, attempt, company, reviewer string, evidence []QuestionEvidence) error {
	if company == "" || len(evidence) == 0 {
		return ErrAssessmentConflict
	}
	for _, item := range evidence {
		if item.PassedCases != nil || item.TotalCases != nil ||
			(item.Score != nil && (*item.Score < 0 || *item.Score > 100)) {
			return ErrAssessmentConflict
		}
	}
	evidence = slices.Clone(evidence)
	slices.SortFunc(evidence, func(a, b QuestionEvidence) int {
		return strings.Compare(a.QuestionID, b.QuestionID)
	})
	tag, err := r.pool.Exec(ctx, `
		UPDATE assessment_attempts a SET non_code_evidence = $3::jsonb
		FROM stage_executions se
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications app ON app.id = pe.application_id
		JOIN job_postings j ON j.id = app.posting_id
		WHERE a.id = $1::uuid AND a.stage_execution_id = se.id AND j.company_id::text = $2
			AND ($4 = '' OR EXISTS (SELECT 1 FROM assessment_review_assignments ra WHERE ra.attempt_id=a.id AND ra.company_id=j.company_id AND ra.interviewer_id::text=$4))
			AND a.submitted_at IS NOT NULL
			AND (pe.status = 'active' OR se.status IN ('passed', 'rejected'))
			AND (
				(a.status = 'pending_grading' AND a.non_code_evidence IS NULL)
				OR (a.status IN ('pending_grading', 'scored') AND a.non_code_evidence = $3::jsonb)
			)
			AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' = 'code')
			AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q
				WHERE q.question->>'format' <> 'code')
			AND NOT EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q
				WHERE q.question->>'format' = 'code'
					AND coalesce(jsonb_array_length(q.question->'test_cases'), 0) = 0)
			AND jsonb_array_length($3::jsonb) = (SELECT count(*) FROM (`+snapshotQuestions+`) q
				WHERE q.question->>'format' <> 'code')
			AND NOT EXISTS (
				SELECT 1 FROM (`+snapshotQuestions+`) q
				WHERE q.question->>'format' <> 'code' AND 1 <> (
					SELECT count(*) FROM jsonb_array_elements($3::jsonb) item
					WHERE item->>'questionId' = q.id::text
						AND ((item ? 'score') = (NOT (`+behavioralQuestion+`)))
						AND ((NOT (`+behavioralQuestion+`)) OR nullif(btrim(item->>'notes'), '') IS NOT NULL)
				)
			)
	`, attempt, company, evidence, reviewer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentConflict
	}
	return nil
}

// GradeNextCodeAttempt claims one submitted attempt. The retry timestamp also
// acts as a lease so concurrent workers do not grade the same attempt.
func (r *AssessmentRepository) GradeNextCodeAttempt(ctx context.Context, runner CodeRunner) (bool, error) {
	var attempt string
	var lease time.Time
	var questions []codeGradingQuestion
	var evidence []QuestionEvidence
	err := r.pool.QueryRow(ctx, `
		WITH next AS (
			SELECT a.id
			FROM assessment_attempts a
			JOIN stage_executions se ON se.id = a.stage_execution_id
			JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
			WHERE (a.status = 'pending_grading' OR (a.status='scored' AND EXISTS (
 SELECT 1 FROM (`+snapshotQuestions+`) q
 WHERE q.question->>'format'='code'
 AND a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','minimum_tests_passed'] IS NULL
 AND a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','threshold'] IS NOT NULL
 AND EXISTS (SELECT 1 FROM jsonb_array_elements(coalesce(a.final_evidence,'[]')) e
 WHERE e->>'questionId'=q.id::text AND NOT e ? 'score')
 ))) AND a.submitted_at IS NOT NULL
				AND (a.code_grading_retry_at IS NULL OR a.code_grading_retry_at <= statement_timestamp())
				AND (pe.status = 'active' OR se.status IN ('passed', 'rejected'))
				AND EXISTS (SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.question->>'format' = 'code')
				AND NOT EXISTS (
					SELECT 1 FROM (`+snapshotQuestions+`) q
					WHERE (q.question->>'format' = 'code'
						AND coalesce(jsonb_array_length(q.question->'test_cases'), 0) = 0)
						OR (q.question->>'format' <> 'code' AND a.non_code_evidence IS NULL)
				)
			ORDER BY a.code_grading_retry_at NULLS FIRST, a.submitted_at, a.id
			LIMIT 1 FOR UPDATE OF a SKIP LOCKED
		)
		UPDATE assessment_attempts a
		SET code_grading_retry_at = statement_timestamp() + interval '5 minutes'
		FROM next WHERE a.id = next.id
		RETURNING a.id::text, a.code_grading_retry_at, a.non_code_evidence, (
			SELECT jsonb_agg(jsonb_build_object('id', q.id, 'question', q.question, 'legacy', (a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','minimum_tests_passed'] IS NULL AND a.configuration_snapshot #> ARRAY['modules',(q.module_ordinal-1)::text,'configuration','definition','threshold'] IS NOT NULL),
				'response', CASE WHEN q.question->>'format' = 'code' THEN a.saved_responses->q.id::text END)
				ORDER BY q.module_ordinal, q.question_ordinal)
			FROM (`+snapshotQuestions+`) q
		)`).Scan(&attempt, &lease, &evidence, &questions)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	var analytics submittedCodeAnalytics
	hasNonCodeEvidence := len(evidence) > 0
	for _, q := range questions {
		if q.Question.Format != "code" && hasNonCodeEvidence {
			continue
		}
		item := QuestionEvidence{QuestionID: q.ID}
		if q.Question.Format == "code" {
			metrics := anadomain.QuestionExecutionMetrics{
				QuestionID:         q.ID,
				ComplexityEstimate: "Unknown",
				Cases:              []anadomain.CaseExecutionMetrics{},
			}
			passed, total := 0, len(q.Question.TestCases)
			weighted, totalWeight := 0.0, 0.0
			for _, test := range q.Question.TestCases {
				totalWeight += float64(test.Weight)
			}
			if strings.TrimSpace(q.Response.Code) != "" {
				metrics.ComplexityEstimate = invwdomain.EstimateTimeComplexity(q.Response.Language, q.Response.Code)
				for index, test := range q.Question.TestCases {
					// Renew before starting a case if the lease may expire during it.
					if time.Until(lease) < time.Minute {
						err := r.pool.QueryRow(ctx, `
							UPDATE assessment_attempts
							SET code_grading_retry_at = statement_timestamp() + interval '5 minutes'
							WHERE id = $1::uuid AND status IN ('pending_grading','scored')
								AND code_grading_retry_at = $2 AND code_grading_retry_at > statement_timestamp()
							RETURNING code_grading_retry_at
						`, attempt, lease).Scan(&lease)
						if err != nil {
							return true, fmt.Errorf("renew code grading lease for attempt %s: %w", attempt, err)
						}
					}
					result, err := runner.RunGradingCase(ctx, q.Response.Language, q.Response.Code, test.Input)
					if err != nil {
						return true, fmt.Errorf("grade attempt %s, question %s: %w", attempt, q.ID, err)
					}
					item.TestCaseRuntimesMs = append(item.TestCaseRuntimesMs, result.RuntimeMs)
					metrics.Cases = append(metrics.Cases, anadomain.CaseExecutionMetrics{
						RuntimeMs: result.RuntimeMs, PeakMemoryBytes: result.PeakMemoryBytes,
						TimedOut: result.TimedOut, RuntimeErrorStatus: result.RuntimeErrorStatus,
					})
					if result.RuntimeErrorStatus != 0 {
						analytics.Scorecard.RuntimeFailures = append(analytics.Scorecard.RuntimeFailures, anadomain.RuntimeFailure{
							QuestionID: q.ID, CaseNumber: index + 1, SandboxStatus: result.RuntimeErrorStatus,
						})
					}
					if result.Succeeded && normalizeCodeOutput(result.Output) == normalizeCodeOutput(test.ExpectedOutput) {
						passed++
						weighted += float64(test.Weight)
					}
				}
			}
			analytics.Execution = append(analytics.Execution, metrics)
			item.PassedCases, item.TotalCases = &passed, &total
			analytics.Scorecard.PassedCases += passed
			analytics.Scorecard.TotalCases += total
			if q.Legacy && totalWeight > 0 {
				score := int(math.Round(100 * weighted / totalWeight))
				item.Score = &score
			} else if total > 0 {
				score := int(math.Round(100 * float64(passed) / float64(total)))
				item.Score = &score
			}
		}
		evidence = append(evidence, item)
	}
	analytics.Lease = lease
	if err := r.finalizeEvidence(ctx, attempt, "", "", evidence, &analytics); err != nil {
		return true, fmt.Errorf("finalize code grading for attempt %s: %w", attempt, err)
	}
	return true, nil
}

func normalizeCodeOutput(value string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	var decoded any
	if json.Unmarshal([]byte(trimmed), &decoded) == nil {
		if canonical, err := json.Marshal(decoded); err == nil {
			return string(canonical)
		}
	}
	return strings.TrimRight(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
}
