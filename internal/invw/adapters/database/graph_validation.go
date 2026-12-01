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
	return r.validateGraphDraft(ctx, tx, company, raw)
}

type GraphValidationError struct{ Issues []GraphIssue }

func (e *GraphValidationError) Error() string {
	return "Resolve the pipeline validation issues before publishing."
}

func (r *PipelineRepository) validateGraphDraft(ctx context.Context, tx pgx.Tx, company string, raw json.RawMessage) ([]GraphIssue, error) {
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
		for _, id := range stage.ModuleIDs {
			var parsed pgtype.UUID
			if parsed.Scan(id) != nil {
				issues = append(issues, GraphIssue{Code: "module", Message: "The selected module is invalid.", Scope: "stage", StageID: fields.ID, Field: "moduleIds"})
				continue
			}
			if _, err := moduleSnapshot(ctx, tx, company, id); err != nil {
				var invalid *domain.InvalidPipelineError
				if errors.As(err, &invalid) {
					issues = append(issues, GraphIssue{Code: "module", Message: invalid.Reason, Scope: "stage", StageID: fields.ID, Field: "moduleIds"})
				} else {
					return nil, err
				}
			}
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

	return issues, nil
}
