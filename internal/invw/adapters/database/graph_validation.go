package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type GraphIssue struct {
	Code        string `json:"code"`
	Message     string `json:"message"`
	Scope       string `json:"scope"`
	StageID     string `json:"stageId,omitempty"`
	Field       string `json:"field,omitempty"`
	FromStageID string `json:"fromStageId,omitempty"`
	ToStageID   string `json:"toStageId,omitempty"`
}

func (r *PipelineRepository) ValidateGraphDraft(ctx context.Context, company, version string, raw json.RawMessage) ([]GraphIssue, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := pipelineVersion(ctx, tx, company, version, false); err != nil {
		return nil, err
	}
	return r.validateGraphDraft(ctx, tx, company, version, raw)
}

type GraphValidationError struct{ Issues []GraphIssue }

func (e *GraphValidationError) Error() string {
	return "Resolve the pipeline validation issues before publishing."
}

func (r *PipelineRepository) validateGraphDraft(ctx context.Context, tx pgx.Tx, company, version string, raw json.RawMessage) ([]GraphIssue, error) {
	var input struct {
		Stages []json.RawMessage `json:"stages"`
		Links  []domain.Link     `json:"links"`
	}
	if err := json.Unmarshal(raw, &input); err != nil || input.Stages == nil || input.Links == nil {
		return nil, &domain.InvalidPipelineError{Reason: "Stages and connections must be arrays."}
	}
	issues := []GraphIssue{}
	add := func(code, message, id string) {
		scope := "stage"
		if id == "" {
			scope = "graph"
		}
		issues = append(issues, GraphIssue{Code: code, Message: message, Scope: scope, StageID: id})
	}
	if len(input.Stages) == 0 {
		add("empty_graph", "Add at least one stage.", "")
	}
	graph := domain.Graph{Stages: []domain.Stage{}, Links: input.Links}
	names := map[string]int{}
	for _, item := range input.Stages {
		var f struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(item, &f) == nil {
			names[strings.TrimSpace(f.Name)]++
		}
	}
	for _, item := range input.Stages {
		var fields struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(item, &fields); err != nil {
			return nil, &domain.InvalidPipelineError{Reason: "Invalid stage."}
		}
		name := strings.TrimSpace(fields.Name)
		if name == "" || names[name] > 1 {
			issues = append(issues, GraphIssue{Code: "stage_name", Message: "Each stage needs a unique, non-empty name.", Scope: "stage", StageID: fields.ID, Field: "name"})
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal(item, &values); err != nil {
			return nil, &domain.InvalidPipelineError{Reason: "Invalid stage."}
		}
		for _, field := range []string{"scheduledStartAt", "scheduledEndAt"} {
			if string(values[field]) == `""` {
				values[field] = json.RawMessage("null")
			}
		}
		cleaned, _ := json.Marshal(values)
		var stage domain.Stage
		if err := json.Unmarshal(cleaned, &stage); err != nil {
			add("invalid_stage", "Check the stage settings and schedule.", fields.ID)
			graph.Stages = append(graph.Stages, domain.Stage{ID: fields.ID})
			continue
		}
		graph.Stages = append(graph.Stages, stage)
		for _, issue := range stage.StageIssues() {
			issues = append(issues, GraphIssue{Code: issue.Code, Message: issue.Message, Scope: "stage", StageID: fields.ID, Field: issue.Field})
		}
		if stage.Interview != nil && len(stage.Interview.InterviewerIDs) > 0 {
			if err := validateInterviewers(ctx, tx, company, stage.Interview.InterviewerIDs); err != nil {
				var invalid *domain.InvalidPipelineError
				if errors.As(err, &invalid) {
					issues = append(issues, GraphIssue{Code: "interviewers", Message: invalid.Reason, Scope: "stage", StageID: fields.ID, Field: "interview.interviewerIds"})
				} else {
					return nil, err
				}
			}
		}
		if len(stage.GraderIDs) > 0 {
			if err := validateInterviewers(ctx, tx, company, stage.GraderIDs); err != nil {
				var invalid *domain.InvalidPipelineError
				if errors.As(err, &invalid) {
					issues = append(issues, GraphIssue{Code: "graders", Message: invalid.Reason, Scope: "stage", StageID: fields.ID, Field: "graderIds"})
				} else {
					return nil, err
				}
			}
		}
		stageNeedsHumanGrader := false
		for _, id := range stage.ModuleIDs {
			var parsed pgtype.UUID
			if parsed.Scan(id) != nil {
				issues = append(issues, GraphIssue{Code: "module", Message: "The selected module is invalid.", Scope: "stage", StageID: fields.ID, Field: "moduleIds"})
				continue
			}
			definition, err := moduleSnapshot(ctx, tx, company, id)
			if err != nil {
				var invalid *domain.InvalidPipelineError
				if errors.As(err, &invalid) {
					issues = append(issues, GraphIssue{Code: "module", Message: invalid.Reason, Scope: "stage", StageID: fields.ID, Field: "moduleIds"})
				} else {
					return nil, err
				}
			} else {
				stageNeedsHumanGrader = stageNeedsHumanGrader || definition.NeedsHumanGrader()
			}
		}
		if stageNeedsHumanGrader && len(stage.GraderIDs) == 0 {
			issues = append(issues, GraphIssue{Code: "grader_required", Message: "This stage has open-ended responses and needs at least one assigned grader.", Scope: "stage", StageID: fields.ID, Field: "graderIds"})
		}
	}

	for _, structural := range graph.StructureIssues() {
		issue := GraphIssue{Code: structural.Code, Message: structural.Message, Scope: "graph", StageID: structural.StageID}
		if structural.StageID != "" {
			issue.Scope = "stage"
		}
		if structural.Link != nil {
			issue.Scope = "connection"
			issue.FromStageID = structural.Link.From
			issue.ToStageID = structural.Link.To
		}
		issues = append(issues, issue)
	}
	var postingDeadline pgtype.Timestamp
	if err := tx.QueryRow(ctx, `SELECT j.application_deadline FROM pipeline_versions v
		JOIN pipelines p ON p.id=v.pipeline_id JOIN job_postings j ON j.id=p.posting_id
		WHERE v.id=$1::uuid AND j.company_id=$2::uuid`, version, company).Scan(&postingDeadline); err != nil {
		return nil, err
	}
	if postingDeadline.Valid {
		first := firstAssessmentStages(graph)
		for _, stage := range graph.Stages {
			if first[stage.ID] && !stage.OpensAt.After(postingDeadline.Time) {
				issues = append(issues, GraphIssue{Code: "assessment_after_posting_deadline", Message: "The first individual assessment on every path must open after the posting deadline.", Scope: "stage", StageID: stage.ID, Field: "scheduledStartAt"})
			}
		}
	}

	return issues, nil
}

// firstAssessmentStages finds assessment nodes reached by at least one path
// that has not visited another assessment. Those are the first individual
// tests on their respective paths and must open after the posting deadline.
func firstAssessmentStages(graph domain.Graph) map[string]bool {
	type state struct {
		id       string
		assessed bool
	}
	stages := make(map[string]domain.Stage, len(graph.Stages))
	indegree := make(map[string]int, len(graph.Stages))
	adj := make(map[string][]string, len(graph.Stages))
	for _, stage := range graph.Stages {
		stages[stage.ID] = stage
	}
	for _, link := range graph.Links {
		if _, fromOK := stages[link.From]; fromOK {
			if _, toOK := stages[link.To]; toOK {
				adj[link.From] = append(adj[link.From], link.To)
				indegree[link.To]++
			}
		}
	}
	queue := make([]state, 0, len(graph.Stages)*2)
	visited := make(map[state]bool, len(graph.Stages)*2)
	for _, stage := range graph.Stages {
		if indegree[stage.ID] == 0 {
			root := state{id: stage.ID}
			queue = append(queue, root)
			visited[root] = true
		}
	}
	first := make(map[string]bool)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		stage := stages[current.id]
		if stage.Type == domain.AssessmentStage && !current.assessed {
			first[current.id] = true
		}
		nextState := state{id: current.id, assessed: current.assessed || stage.Type == domain.AssessmentStage}
		for _, next := range adj[current.id] {
			nextState.id = next
			if !visited[nextState] {
				visited[nextState] = true
				queue = append(queue, nextState)
			}
		}
	}
	return first
}
