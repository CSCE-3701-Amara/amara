package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	anadatabase "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrAssessmentConflict = errors.New("assessment is not open for this action")

const behavioralOnly = `jsonb_array_length(a.configuration_snapshot->'modules') > 0
	AND NOT EXISTS (
		SELECT 1 FROM jsonb_array_elements(a.configuration_snapshot->'modules') m
		WHERE m #>> '{configuration,definition,type}' IS DISTINCT FROM 'behavioral'
		  AND (m #> '{configuration,definition,behavioral}' = 'true'::jsonb) IS NOT TRUE
	)`

const behavioralQuestion = `coalesce(
	a.configuration_snapshot #>> ARRAY['modules', (q.module_ordinal - 1)::text, 'configuration', 'definition', 'type'] = 'behavioral'
	OR a.configuration_snapshot #> ARRAY['modules', (q.module_ordinal - 1)::text, 'configuration', 'definition', 'behavioral'] = 'true'::jsonb,
	false)`

// Snapshot ordinals are stable for existing attempts, including selected library questions.
const snapshotQuestions = `
	SELECT md5(a.id::text || ':' || m.ordinal || ':' || q.ordinal)::uuid AS id,
		m.item->>'module_id' AS module_id, q.item AS question,
		m.ordinal AS module_ordinal, q.ordinal AS question_ordinal
	FROM jsonb_array_elements(a.selected_content) WITH ORDINALITY m(item, ordinal)
	CROSS JOIN LATERAL jsonb_array_elements(m.item->'questions') WITH ORDINALITY q(item, ordinal)
`

type AssessmentRepository struct{ pool *pgxpool.Pool }

func NewAssessmentRepository(pool *pgxpool.Pool) *AssessmentRepository {
	return &AssessmentRepository{pool: pool}
}

type AssessmentAttempt struct {
	ID               string          `json:"id"`
	InstanceID       string          `json:"instanceId"`
	StageExecutionID string          `json:"stageExecutionId"`
	Status           string          `json:"status"`
	StartedAt        *time.Time      `json:"startedAt"`
	Deadline         time.Time       `json:"deadline"`
	SubmittedAt      *time.Time      `json:"submittedAt"`
	AutoSubmitted    bool            `json:"autoSubmitted"`
	Questions        json.RawMessage `json:"questions"`
	SavedResponses   json.RawMessage `json:"savedResponses"`
}

func (r *AssessmentRepository) CandidateAttempt(ctx context.Context, candidate, id string, start, submit bool) (AssessmentAttempt, error) {
	return r.CandidateAttemptWithConsent(ctx, candidate, id, start, submit, "")
}

func (r *AssessmentRepository) CandidateAttemptWithConsent(ctx context.Context, candidate, id string, start, submit bool, consentVersion string) (AssessmentAttempt, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return AssessmentAttempt{}, err
	}
	defer tx.Rollback(ctx)
	var attemptID string
	err = tx.QueryRow(ctx, `
		SELECT a.id::text FROM assessment_attempts a
		JOIN stage_executions se ON se.id = a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		WHERE a.candidate_id = $1::uuid AND
			(CASE WHEN $3 THEN a.instance_id ELSE a.id END) = $2::uuid
			AND (NOT ($3 OR $4) OR (pe.status = 'active' AND a.company_ban_paused_at IS NULL))
			AND (NOT ($3 OR $4) OR a.submitted_at IS NOT NULL
				OR se.status IN ('available', 'in_progress'))
		FOR UPDATE OF a`, candidate, id, start, submit).Scan(&attemptID)
	if err != nil {
		return AssessmentAttempt{}, err
	}
	if start && consentVersion != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE assessment_attempts SET
				ai_assistance_consent_at=coalesce(ai_assistance_consent_at,statement_timestamp()),
				ai_assistance_consent_version=coalesce(ai_assistance_consent_version,$2)
			WHERE id=$1::uuid AND candidate_id=$3::uuid`, attemptID, consentVersion, candidate); err != nil {
			return AssessmentAttempt{}, err
		}
	}
	if start || submit {
		if _, err = tx.Exec(ctx, `
			UPDATE assessment_attempts a
			SET status = CASE
				WHEN a.deadline <= statement_timestamp() AND a.started_at IS NULL THEN 'missed'
				WHEN $2 AND a.status = 'available' AND a.deadline > statement_timestamp() THEN 'in_progress'
				WHEN a.started_at IS NOT NULL AND ($3 OR a.deadline <= statement_timestamp())
					THEN CASE WHEN `+behavioralOnly+` THEN 'submitted' ELSE 'pending_grading' END
				ELSE a.status END,
				started_at = CASE WHEN $2 AND a.status = 'available' AND a.deadline > statement_timestamp()
					THEN statement_timestamp() ELSE a.started_at END,
				deadline = CASE WHEN $2 AND a.status = 'available' AND a.deadline > statement_timestamp()
					THEN least(a.deadline, statement_timestamp() + (
						SELECT min((m->>'active_time_limit')::interval)
						FROM jsonb_array_elements(a.configuration_snapshot->'modules') m
					)) ELSE a.deadline END,
				submitted_at = CASE WHEN a.started_at IS NOT NULL AND ($3 OR a.deadline <= statement_timestamp())
					THEN least(a.deadline, statement_timestamp()) END,
				auto_submitted = a.started_at IS NOT NULL AND a.deadline <= statement_timestamp()
			WHERE a.id = $1::uuid AND a.status IN ('available', 'in_progress')
		`, attemptID, start, submit); err != nil {
			return AssessmentAttempt{}, err
		}
		if _, err = tx.Exec(ctx, `
			UPDATE assessment_instances i SET status = a.status, started_at = a.started_at AT TIME ZONE 'UTC',
				deadline = a.deadline AT TIME ZONE 'UTC'
			FROM assessment_attempts a WHERE a.id = $1::uuid AND i.id = a.instance_id
		`, attemptID); err != nil {
			return AssessmentAttempt{}, err
		}
	}
	var attempt AssessmentAttempt
	err = tx.QueryRow(ctx, `
		SELECT a.id::text, a.instance_id::text, a.stage_execution_id::text, a.status,
			a.started_at, a.deadline, a.submitted_at, a.auto_submitted,
			CASE WHEN a.started_at IS NULL THEN '[]'::jsonb ELSE coalesce((
				SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
					'id', q.id, 'prompt', q.question->'prompt', 'responseFormat', q.question->'format',
					'sampleInput', CASE WHEN q.question->>'format' = 'code' THEN q.question->'sample_input' END,
					'sampleOutput', CASE WHEN q.question->>'format' = 'code' THEN q.question->'sample_output' END,
					'options', q.question->'options', 'position', q.question_ordinal - 1,
					'maxResponseLength', coalesce((q.question->>'max_response_length')::int,2000)))
					ORDER BY q.module_ordinal, q.question_ordinal)
				FROM (`+snapshotQuestions+`) q
			), '[]'::jsonb) END, a.saved_responses
		FROM assessment_attempts a WHERE a.id = $1::uuid`, attemptID).
		Scan(&attempt.ID, &attempt.InstanceID, &attempt.StageExecutionID, &attempt.Status,
			&attempt.StartedAt, &attempt.Deadline, &attempt.SubmittedAt, &attempt.AutoSubmitted, &attempt.Questions, &attempt.SavedResponses)
	if err != nil {
		return AssessmentAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AssessmentAttempt{}, err
	}
	if (start && attempt.Status != "in_progress") || (submit && attempt.SubmittedAt == nil) {
		return AssessmentAttempt{}, ErrAssessmentConflict
	}
	return attempt, nil
}

func (r *AssessmentRepository) SaveAnswer(ctx context.Context, candidate, attempt, question string, response json.RawMessage) (time.Time, error) {
	var savedAt time.Time
	err := r.pool.QueryRow(ctx, `
		UPDATE assessment_attempts a
		SET saved_responses = jsonb_set(a.saved_responses, ARRAY[$3::uuid::text], $4::jsonb)
		WHERE a.id = $2::uuid AND a.candidate_id = $1::uuid
			AND a.status = 'in_progress' AND a.company_ban_paused_at IS NULL AND a.deadline > clock_timestamp()
			AND EXISTS (
				SELECT 1 FROM stage_executions se JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
				WHERE se.id = a.stage_execution_id AND pe.status = 'active'
					AND se.status IN ('available', 'in_progress')
			)
			AND EXISTS (
				SELECT 1 FROM (`+snapshotQuestions+`) q WHERE q.id = $3::uuid
				AND ($4::jsonb = 'null'::jsonb OR CASE q.question->>'format'
					WHEN 'short_text' THEN jsonb_typeof($4::jsonb) = 'string' AND length($4::jsonb #>> '{}') <= coalesce((q.question->>'max_response_length')::int,2000)
					WHEN 'long_text' THEN jsonb_typeof($4::jsonb) = 'string' AND length($4::jsonb #>> '{}') <= coalesce((q.question->>'max_response_length')::int,2000)
					WHEN 'code' THEN jsonb_typeof($4::jsonb->'code') = 'string'
						AND jsonb_typeof($4::jsonb->'language') = 'string'
						AND nullif(btrim($4::jsonb->>'language'), '') IS NOT NULL
					WHEN 'video' THEN jsonb_typeof($4::jsonb->'videoUrl') = 'string'
						AND $4::jsonb->>'videoUrl' ~ '^https?://[^[:space:]]+$'
					WHEN 'multiple_choice' THEN CASE WHEN jsonb_typeof($4::jsonb) = 'array' THEN (
						SELECT count(*) = count(DISTINCT selection) AND coalesce(bool_and(
							CASE WHEN jsonb_typeof(selection) = 'number' THEN
								selection::numeric = trunc(selection::numeric)
								AND selection::numeric >= 0
								AND selection::numeric < jsonb_array_length(q.question->'options')
							ELSE false END), true)
						FROM jsonb_array_elements($4::jsonb) selection
					) ELSE false END
					ELSE false END)
			)
		RETURNING clock_timestamp()
	`, candidate, attempt, question, response).Scan(&savedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrAssessmentConflict
	}
	return savedAt, err
}

// QuestionEvidence is keyed to the immutable question projection for this attempt.
// Evaluator integrations call FinalizeEvidence directly. Human callers are scoped
// to their posting and can only provide evidence for human-evaluated questions.
type QuestionEvidence struct {
	QuestionID         string   `json:"questionId"`
	PassedCases        *int     `json:"passedCases,omitempty"`
	TotalCases         *int     `json:"totalCases,omitempty"`
	TestCaseRuntimesMs []*int64 `json:"testCaseRuntimesMs,omitempty"`
	Score              *int     `json:"score,omitempty"`
	Notes              string   `json:"notes,omitempty"`
}

func (r *AssessmentRepository) FinalizeEvidence(ctx context.Context, attemptID, company string, evidence []QuestionEvidence) error {
	return r.finalizeEvidence(ctx, attemptID, company, "", evidence, nil)
}

// FinalizeAssignedEvidence limits human evaluation to the reviewer assigned to
// this attempt. Company evaluators and workers use FinalizeEvidence.
func (r *AssessmentRepository) FinalizeAssignedEvidence(ctx context.Context, attemptID, company, reviewer string, evidence []QuestionEvidence) error {
	if company == "" || reviewer == "" {
		return ErrAssessmentConflict
	}
	return r.SaveQuestionReviewEvidence(ctx, attemptID, company, "interviewer", reviewer, evidence)
}

func (r *AssessmentRepository) finalizeEvidence(ctx context.Context, attemptID, company, reviewer string, evidence []QuestionEvidence, analytics *submittedCodeAnalytics) error {
	if len(evidence) == 0 {
		return ErrAssessmentConflict
	}
	for _, item := range evidence {
		if item.Score != nil && (*item.Score < 0 || *item.Score > 100) {
			return ErrAssessmentConflict
		}
	}
	evidence = slices.Clone(evidence)
	slices.SortFunc(evidence, func(a, b QuestionEvidence) int {
		return strings.Compare(a.QuestionID, b.QuestionID)
	})
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize with advancement before locking the attempt so the next
	// statement sees any stage decision committed while this lock was pending.
	if _, err := tx.Exec(ctx, `
		SELECT app.id FROM applications app
		JOIN pipeline_executions pe ON pe.application_id = app.id
		JOIN stage_executions se ON se.pipeline_execution_id = pe.id
		JOIN assessment_attempts a ON a.stage_execution_id = se.id
		JOIN job_postings j ON j.id = app.posting_id
		WHERE a.id = $1::uuid AND ($2 = '' OR j.company_id::text = $2)
			AND ($3 = '' OR EXISTS (SELECT 1 FROM assessment_review_assignments ra WHERE ra.attempt_id=a.id AND ra.company_id=j.company_id AND ra.interviewer_id::text=$3))
		FOR NO KEY UPDATE OF app
	`, attemptID, company, reviewer); err != nil {
		return err
	}
	var lockedID string
	var currentLease *time.Time
	if err := tx.QueryRow(ctx, `SELECT id::text, code_grading_retry_at FROM assessment_attempts WHERE id = $1::uuid FOR UPDATE`,
		attemptID).Scan(&lockedID, &currentLease); err != nil {
		return err
	}
	if analytics != nil && (currentLease == nil || !currentLease.Equal(analytics.Lease)) {
		return ErrAssessmentConflict
	}
	var finalized bool
	err = tx.QueryRow(ctx, `
		WITH finalized AS (
			UPDATE assessment_attempts a
			SET status = 'scored', final_evidence = $2::jsonb, code_partial_evidence = '[]'::jsonb,
				evaluated_at = statement_timestamp(),
				final_score = (
					SELECT CASE WHEN count(*) = count(item->>'score') AND sum(coalesce((q.question->>'points')::numeric,1)) > 0
						THEN round(sum((item->>'score')::numeric * coalesce((q.question->>'points')::numeric,1)) / sum(coalesce((q.question->>'points')::numeric,1)))::int END
					FROM jsonb_array_elements($2::jsonb) item
					JOIN (`+snapshotQuestions+`) q ON q.id::text=item->>'questionId'
				)
			WHERE a.id = $1::uuid AND (a.status IN ('pending_grading', 'submitted') OR ($3='' AND a.status='scored' AND a.final_score IS NULL))
				AND a.submitted_at IS NOT NULL
				AND EXISTS (
					SELECT 1 FROM stage_executions se
					JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
					JOIN applications app ON app.id = pe.application_id
					JOIN job_postings j ON j.id = app.posting_id
					WHERE se.id = a.stage_execution_id
						AND (pe.status = 'active' OR se.status IN ('passed', 'rejected'))
						AND ($3 = '' OR j.company_id::text = $3)
						AND ($4 = '' OR EXISTS (SELECT 1 FROM assessment_review_assignments ra WHERE ra.attempt_id=a.id AND ra.company_id=j.company_id AND ra.interviewer_id::text=$4))
				)
				AND jsonb_array_length($2::jsonb) = (SELECT count(*) FROM (`+snapshotQuestions+`) q)
				AND NOT EXISTS (
					SELECT 1 FROM (`+snapshotQuestions+`) q
					LEFT JOIN LATERAL (
						SELECT count(*) AS copies, jsonb_agg(item)->0 AS item
						FROM jsonb_array_elements($2::jsonb) item
						WHERE item->>'questionId' = q.id::text
					) e ON true
					WHERE e.copies <> 1 OR CASE
						WHEN q.question->>'format' = 'code' THEN
							($3 <> '' OR $4 <> '') OR coalesce(jsonb_array_length(q.question->'test_cases'), 0) = 0
							OR (e.item->>'totalCases')::int IS DISTINCT FROM jsonb_array_length(q.question->'test_cases')
							OR NOT coalesce((e.item->>'passedCases')::int BETWEEN 0 AND (e.item->>'totalCases')::int, false)
						ELSE
							e.item ? 'passedCases' OR e.item ? 'totalCases' OR e.item ? 'testCaseRuntimesMs'
							OR ((`+behavioralQuestion+`) = (e.item ? 'score'))
							OR ((`+behavioralQuestion+`) AND nullif(btrim(e.item->>'notes'), '') IS NULL)
						END
				)
			RETURNING instance_id, status
		), mirrored AS (
			UPDATE assessment_instances i SET status = f.status FROM finalized f WHERE i.id = f.instance_id
			RETURNING i.id
		)
		SELECT EXISTS (SELECT 1 FROM mirrored) OR EXISTS (
			SELECT 1 FROM assessment_attempts a
			JOIN stage_executions se ON se.id = a.stage_execution_id
			JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
			JOIN applications app ON app.id = pe.application_id
			JOIN job_postings j ON j.id = app.posting_id
			WHERE a.id = $1::uuid AND a.status = 'scored' AND a.final_evidence = $2::jsonb
				AND ($3 = '' OR j.company_id::text = $3)
				AND ($4 = '' OR EXISTS (SELECT 1 FROM assessment_review_assignments ra WHERE ra.attempt_id=a.id AND ra.company_id=j.company_id AND ra.interviewer_id::text=$4))
		)
	`, attemptID, evidence, company, reviewer).Scan(&finalized)
	if err != nil {
		return err
	}
	if !finalized {
		return ErrAssessmentConflict
	}
	if err := persistAssessmentResult(ctx, tx, attemptID); err != nil {
		return fmt.Errorf("persist finalized assessment result: %w", err)
	}
	if analytics != nil {
		if err := anadatabase.SaveTechnicalScorecard(ctx, tx, attemptID, analytics.Scorecard); err != nil {
			return fmt.Errorf("persist technical scorecard: %w", err)
		}
		if err := anadatabase.SaveExecutionMetrics(ctx, tx, attemptID, analytics.Execution); err != nil {
			return fmt.Errorf("persist execution metrics: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func persistAssessmentResult(ctx context.Context, tx pgx.Tx, attemptID string) error {
	if attemptID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO assessment_results (
			id, instance_id, passed, score, is_disclosed, attempt_id, scored_at
		)
		SELECT gen_random_uuid(), i.id,
			CASE WHEN se.status = 'passed' THEN true WHEN se.status = 'rejected' THEN false END,
			t.final_score, false, t.id, t.evaluated_at
		FROM assessment_attempts t
		JOIN assessment_instances i ON i.id = t.instance_id
		JOIN stage_executions se ON se.id = t.stage_execution_id
		WHERE t.id = $1::uuid
			AND t.status = 'scored' AND t.evaluated_at IS NOT NULL
			AND se.status IN ('passed', 'rejected', 'held', 'pending_grading')
		ON CONFLICT (instance_id) DO UPDATE SET
			passed = coalesce(EXCLUDED.passed, assessment_results.passed),
			score = EXCLUDED.score,
			attempt_id = EXCLUDED.attempt_id,
			scored_at = EXCLUDED.scored_at
	`, attemptID)
	return err
}

type AssessmentResultRelease struct {
	AttemptID           string    `json:"attemptId"`
	AnonymousIdentifier string    `json:"anonymousIdentifier"`
	Draft               string    `json:"draft"`
	FeedbackMode        string    `json:"feedbackMode"`
	AIGenerated         bool      `json:"aiGenerated"`
	CanRelease          bool      `json:"canRelease"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

// PendingAssessmentDecisions is independent of candidate disclosure: releasing
// a score must not remove the hiring manager's outstanding stage decision.
func (r *AssessmentRepository) PendingAssessmentDecisions(ctx context.Context, company string, limit, offset int) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `
		SELECT jsonb_build_object('data', coalesce(jsonb_agg(item ORDER BY evaluated_at, id), '[]'::jsonb))
		FROM (
			SELECT a.evaluated_at, a.id, jsonb_build_object(
				'attemptId', a.id, 'stageExecutionId', se.id, 'stageId', s.id,
				'postingId', posting.id, 'postingTitle', posting.title, 'stageName', s.name,
				'anonymousIdentifier', pe.anonymous_identifier,
				'status', se.status, 'score', a.final_score,
				'resultReleased', coalesce(ar.disclosed_at <= statement_timestamp(), ar.is_disclosed, false)
			) AS item
			FROM assessment_attempts a
			JOIN stage_executions se ON se.id = a.stage_execution_id
			JOIN pipeline_stages s ON s.id = se.stage_id
			JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
			JOIN applications app ON app.id = pe.application_id
			JOIN job_postings posting ON posting.id = app.posting_id
			LEFT JOIN assessment_results ar ON ar.instance_id = a.instance_id
			WHERE posting.company_id = $1::uuid
				AND a.status = 'scored' AND a.evaluated_at IS NOT NULL
				AND se.status = 'held' AND pe.status = 'active' AND app.status = 'admitted'
			ORDER BY a.evaluated_at, a.id LIMIT $2 OFFSET $3
		) pending`, company, limit, offset).Scan(&result)
	return result, err
}

func (r *AssessmentRepository) PendingAssessmentResultReleases(ctx context.Context, company string, limit, offset int) ([]AssessmentResultRelease, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.id::text, pe.anonymous_identifier::text,
			CASE WHEN s.feedback_mode = 'human' THEN '' ELSE coalesce(d.candidate_feedback_draft, '') END,
			s.feedback_mode,
			(s.feedback_mode = 'ai' OR (s.feedback_mode = 'ai_with_approval' AND d.attempt_id IS NOT NULL)),
			true, coalesce(d.updated_at, a.evaluated_at)
		FROM assessment_attempts a
		JOIN stage_executions se ON se.id = a.stage_execution_id
		JOIN pipeline_stages s ON s.id = se.stage_id
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications app ON app.id = pe.application_id
		JOIN job_postings posting ON posting.id = app.posting_id
		JOIN assessment_results ar ON ar.instance_id = a.instance_id
		LEFT JOIN assessment_ai_feedback_drafts d ON d.attempt_id = a.id AND d.company_id = $1::uuid
		WHERE posting.company_id = $1::uuid
			AND a.status = 'scored' AND a.evaluated_at IS NOT NULL
			AND coalesce(ar.disclosed_at <= statement_timestamp(), ar.is_disclosed) IS NOT TRUE
		ORDER BY coalesce(d.updated_at, a.evaluated_at) DESC, a.id
		LIMIT $2 OFFSET $3`, company, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query pending assessment result releases: %w", err)
	}
	defer rows.Close()
	results := make([]AssessmentResultRelease, 0)
	for rows.Next() {
		var item AssessmentResultRelease
		if err := rows.Scan(&item.AttemptID, &item.AnonymousIdentifier, &item.Draft, &item.FeedbackMode,
			&item.AIGenerated, &item.CanRelease, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan pending assessment result release: %w", err)
		}
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read pending assessment result releases: %w", err)
	}
	return results, nil
}

func (r *AssessmentRepository) ReleaseAssessmentResult(ctx context.Context, attemptID, company, feedback string, aiGenerated bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var resultID, candidateID, candidateEmail, applicationID, instanceID, postingTitle string
	var releasedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE assessment_results ar
		SET feedback = NULLIF($3, ''),
			feedback_is_ai_generated = CASE WHEN $3 = '' THEN false ELSE $4 END,
			feedback_approved_at = CASE
				WHEN $3 = '' THEN NULL
				WHEN s.feedback_mode='ai' THEN ar.feedback_approved_at
				ELSE coalesce(ar.feedback_approved_at, statement_timestamp()) END,
			disclosed_at = CASE WHEN ar.disclosed_at IS NULL OR ar.disclosed_at > statement_timestamp()
				THEN statement_timestamp() ELSE ar.disclosed_at END,
			is_disclosed = true
		FROM assessment_attempts t
		JOIN assessment_instances i ON i.id = t.instance_id
		JOIN stage_executions se ON se.id = t.stage_execution_id
		JOIN pipeline_stages s ON s.id = se.stage_id
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications app ON app.id = pe.application_id
		JOIN job_postings j ON j.id = app.posting_id
		JOIN candidates c ON c.id = app.cand_id
		WHERE t.id = $1::uuid AND j.company_id::text = $2
			AND ar.instance_id = i.id
			AND t.status = 'scored' AND t.evaluated_at IS NOT NULL
			AND ($3 = '' OR s.feedback_mode='ai_with_approval'
				OR (s.feedback_mode='ai' AND $4) OR (s.feedback_mode='human' AND NOT $4))
			AND (
				(ar.disclosed_at IS NULL AND ar.is_disclosed IS NOT TRUE)
				OR (ar.feedback IS NOT DISTINCT FROM NULLIF($3, '') AND ar.feedback_is_ai_generated =
					CASE WHEN $3 = '' THEN false ELSE $4 END)
			)
		RETURNING ar.id::text,app.cand_id::text,i.application_id::text,i.id::text,j.title,
			coalesce(c.email,''),ar.disclosed_at
	`, attemptID, company, feedback, aiGenerated).Scan(&resultID, &candidateID, &applicationID, &instanceID,
		&postingTitle, &candidateEmail, &releasedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAssessmentConflict
		}
		return fmt.Errorf("release candidate assessment result: %w", err)
	}
	body := "Your assessment results and feedback for " + postingTitle + " are available."
	title, emailSubject := "Assessment feedback is ready", "Your assessment feedback is ready"
	if feedback == "" {
		body = "Your assessment result for " + postingTitle + " is available."
		title, emailSubject = "Assessment result is ready", "Your assessment result is ready"
	}
	metadataValues := map[string]any{
		"aiGenerated":   feedback != "" && aiGenerated,
		"applicationId": applicationID,
		"factLabel":     "Role",
		"factValue":     postingTitle,
	}
	if len([]rune(feedback)) <= 5000 && strings.TrimSpace(feedback) != "" {
		metadataValues["quote"] = feedback
		metadataValues["detail"] = "This feedback was approved by the hiring team. Open AMARA to view your full assessment result."
	} else if feedback == "" {
		metadataValues["detail"] = "Your assessment result is available in AMARA."
	} else {
		metadataValues["detail"] = "Your approved feedback and assessment result are available in AMARA."
	}
	metadata, err := json.Marshal(metadataValues)
	if err != nil {
		return fmt.Errorf("encode released assessment feedback notification: %w", err)
	}
	var recipient any = strings.TrimSpace(candidateEmail)
	emailStatus := "pending"
	if recipient == "" {
		recipient, emailStatus = nil, "skipped"
	}
	actionURL := fmt.Sprintf("/candidate/assessments/%s?state=result&application=%s", instanceID, applicationID)
	_, err = tx.Exec(ctx, `
		INSERT INTO notifications (
			account_type,account_id,event_key,event_type,title,body,action_url,metadata,
			resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at
		)
		VALUES ('candidate',$1::uuid,$2,'assessment.feedback.released',
			$10,$3,$4,$5::jsonb,$6::uuid,$7,$8,
			$11,$9,
			CASE WHEN $9='pending' THEN statement_timestamp() ELSE NULL END)
		ON CONFLICT(event_key) DO NOTHING`, candidateID, "assessment.result:"+resultID+":feedback", body, actionURL,
		metadata, resultID, releasedAt.UTC().Format(time.RFC3339Nano), recipient, emailStatus, title, emailSubject)
	if err != nil {
		return fmt.Errorf("queue assessment feedback notification: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit released assessment feedback: %w", err)
	}
	return nil
}

func (r *AssessmentRepository) RecordInterviewOutcome(ctx context.Context, interview, company, interviewer, outcome string) (json.RawMessage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var result json.RawMessage
	var companyID, companyEmail, candidateID, candidateEmail, applicationID, postingTitle, stageName, anonymousID, savedOutcome string
	err = tx.QueryRow(ctx, `
		UPDATE interviews i SET status = 'completed', outcome = $4,
			updated_at = CASE WHEN i.status = 'completed' THEN i.updated_at ELSE statement_timestamp() END
		FROM stage_executions se
		JOIN pipeline_stages s ON s.id = se.stage_id
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications a ON a.id = pe.application_id
		JOIN candidates candidate ON candidate.id=a.cand_id
		JOIN job_postings j ON j.id = a.posting_id
		JOIN companies co ON co.id=j.company_id
		WHERE i.id = $1::uuid AND i.stage_execution_id = se.id
			AND (($2 <> '' AND j.company_id::text = $2) OR EXISTS (
				SELECT 1 FROM interviewer_assignments ia
				WHERE ia.interview_id = i.id AND ia.staff_interviewer_id::text = $3
			))
			AND ((i.status = 'confirmed' AND i.scheduled_end_at <= statement_timestamp() AND pe.status = 'active')
				OR (i.status = 'completed' AND i.outcome = $4))
		RETURNING jsonb_build_object('id', i.id, 'stageExecutionId', i.stage_execution_id,
			'scheduledStartAt', i.scheduled_start_at, 'scheduledEndAt', i.scheduled_end_at,
			'status', i.status, 'outcome', i.outcome, 'rescheduleCount', i.reschedule_count,
			'createdAt', i.created_at, 'updatedAt', i.updated_at),j.company_id::text,coalesce(co.email,''),a.cand_id::text,
			coalesce(candidate.email,''),a.id::text,j.title,coalesce(s.name,'Interview'),pe.anonymous_identifier::text,i.outcome
	`, interview, company, interviewer, outcome).Scan(&result, &companyID, &companyEmail, &candidateID,
		&candidateEmail, &applicationID, &postingTitle, &stageName, &anonymousID, &savedOutcome)
	if err != nil {
		return nil, err
	}
	candidateLabel := anonymousID
	if len(candidateLabel) > 8 {
		candidateLabel = candidateLabel[:8]
	}
	managerBody := "Interview exception for " + candidateLabel + " in " + stageName + " for " + postingTitle + ": " + strings.ReplaceAll(savedOutcome, "_", " ") + ". Review the interview and decide how to proceed."
	managerMetadata, err := json.Marshal(map[string]any{"applicationId": applicationID, "stage": stageName, "outcome": savedOutcome, "anonymousIdentifier": anonymousID})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,
		resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
		VALUES('company',$1::uuid,$2,'interview.exception','Interview needs review',$3,'/employer/interviews',$4::jsonb,
		$5::uuid,$6,NULLIF(btrim($7),''),'Interview needs review',CASE WHEN NULLIF(btrim($7),'') IS NULL THEN 'skipped' ELSE 'pending' END,
		CASE WHEN NULLIF(btrim($7),'') IS NULL THEN NULL ELSE statement_timestamp() END)
		ON CONFLICT(event_key) DO NOTHING`, companyID, "interview.exception:"+interview+":"+savedOutcome,
		managerBody, managerMetadata, interview, savedOutcome, companyEmail); err != nil {
		return nil, err
	}
	if savedOutcome == "interviewer_absent" {
		candidateBody := "Your interview for " + postingTitle + " could not proceed because an interviewer was unavailable. The hiring team will follow up about another time."
		candidateMetadata, marshalErr := json.Marshal(map[string]any{"applicationId": applicationID, "stage": stageName, "outcome": savedOutcome})
		if marshalErr != nil {
			return nil, marshalErr
		}
		if _, err := tx.Exec(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,
			resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
			VALUES('candidate',$1::uuid,$2,'interview.reschedule.pending','The hiring team will reschedule your interview',$3,
			$4,$5::jsonb,$6::uuid,$7,NULLIF(btrim($8),''),'Interview update',
			CASE WHEN NULLIF(btrim($8),'') IS NULL THEN 'skipped' ELSE 'pending' END,
			CASE WHEN NULLIF(btrim($8),'') IS NULL THEN NULL ELSE statement_timestamp() END)
			ON CONFLICT(event_key) DO NOTHING`, candidateID, "interview.reschedule:"+interview+":"+savedOutcome,
			candidateBody, "/candidate/interviews", candidateMetadata, interview, savedOutcome, candidateEmail); err != nil {
			return nil, err
		}
	}
	return result, tx.Commit(ctx)
}

func (r *AssessmentRepository) ListInstances(ctx context.Context, candidate, application string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `
		SELECT coalesce(jsonb_agg(jsonb_build_object('id', i.id, 'applicationId', i.application_id,
			'stageId', i.stage_id, 'status', a.status, 'startedAt', a.started_at, 'deadline', a.deadline)
			ORDER BY a.deadline, i.id) FILTER (WHERE a.id IS NOT NULL), '[]'::jsonb)
		FROM applications app
		LEFT JOIN assessment_instances i ON i.application_id = app.id
		LEFT JOIN assessment_attempts a ON a.instance_id = i.id AND a.candidate_id = app.cand_id
		WHERE app.id = $2::uuid AND app.cand_id = $1::uuid
		GROUP BY app.id
	`, candidate, application).Scan(&result)
	return result, err
}

func (r *AssessmentRepository) ReviewEvaluation(ctx context.Context, attempt, company string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `
		SELECT jsonb_build_object('status', a.status, 'submittedAt', a.submitted_at,
			'finalScore', a.final_score, 'evaluatedAt', a.evaluated_at,
			'evidence', coalesce(a.final_evidence, a.non_code_evidence),
			'questions', coalesce((
				SELECT jsonb_agg(jsonb_build_object('id', q.id, 'moduleId', q.module_id,
					'prompt', q.question->'prompt', 'format', q.question->'format', 'options', q.question->'options',
					'response', a.saved_responses->q.id::text) ORDER BY q.module_ordinal, q.question_ordinal)
				FROM (`+snapshotQuestions+`) q
			), '[]'::jsonb))
		FROM assessment_attempts a
		JOIN stage_executions se ON se.id = a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		JOIN applications app ON app.id = pe.application_id
		JOIN job_postings j ON j.id = app.posting_id
		WHERE a.id = $1::uuid AND j.company_id::text = $2 AND a.submitted_at IS NOT NULL
	`, attempt, company).Scan(&result)
	return result, err
}

func (r *AssessmentRepository) CanRunCode(ctx context.Context, candidate, attempt string) (bool, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id WHERE a.id=$1::uuid AND a.candidate_id=$2::uuid AND a.status='in_progress' AND a.company_ban_paused_at IS NULL AND a.deadline>clock_timestamp() AND pe.status='active' AND se.status IN ('available','in_progress'))`, attempt, candidate).Scan(&allowed)
	return allowed, err
}
