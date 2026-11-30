package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

var ErrGraphConflict = errors.New("This draft was changed elsewhere. Reload it before saving again.")

func (r *PipelineRepository) GraphDraft(ctx context.Context, company, version string) (json.RawMessage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	published, err := pipelineVersion(ctx, tx, company, version, false)
	if err != nil {
		return nil, err
	}
	var draft json.RawMessage
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT graph_draft,graph_revision FROM pipeline_versions WHERE id=$1::uuid`, version).Scan(&draft, &revision); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if published {
		return nil, nil
	}
	if len(draft) == 0 {
		return nil, nil
	}
	var object map[string]json.RawMessage
	if err = json.Unmarshal(draft, &object); err != nil {
		return nil, err
	}
	object["revision"], err = json.Marshal(revision)
	if err != nil {
		return nil, err
	}
	return json.Marshal(object)
}

func (r *PipelineRepository) SaveGraphDraft(ctx context.Context, company, version string, draft json.RawMessage, revision int64) (json.RawMessage, error) {
	var graph struct {
		Stages []struct {
			ID string `json:"id"`
		} `json:"stages"`
		Links []domain.Link `json:"links"`
	}
	if err := json.Unmarshal(draft, &graph); err != nil || graph.Stages == nil || graph.Links == nil {
		return nil, &domain.InvalidPipelineError{Reason: "Stages and connections must be arrays."}
	}
	if len(graph.Stages) > 100 || len(graph.Links) > 1000 {
		return nil, &domain.InvalidPipelineError{Reason: "Graph exceeds 100 stages or 1000 connections."}
	}
	ids := make(map[string]bool, len(graph.Stages))
	for _, stage := range graph.Stages {
		if stage.ID == "" || ids[stage.ID] {
			return nil, &domain.InvalidPipelineError{Reason: "Each stage needs a unique ID."}
		}
		ids[stage.ID] = true
	}
	edges := map[domain.Link]bool{}
	for _, link := range graph.Links {
		if !ids[link.From] || !ids[link.To] || link.From == link.To || edges[link] {
			return nil, &domain.InvalidPipelineError{Reason: "Connections must refer to distinct stages and cannot be duplicated."}
		}
		edges[link] = true
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	published, err := pipelineVersion(ctx, tx, company, version, true)
	if err != nil {
		return nil, err
	}
	if published {
		return nil, domain.ErrPipelineLocked
	}
	var next int64
	err = tx.QueryRow(ctx, `UPDATE pipeline_versions SET graph_draft=$2::jsonb, graph_revision=graph_revision+1 WHERE id=$1::uuid AND graph_revision=$3 RETURNING graph_revision`, version, draft, revision).Scan(&next)
	if err != nil {
		if errors.Is(pipelineError(err), domain.ErrPipelineNotFound) {
			return nil, ErrGraphConflict
		}
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if err = json.Unmarshal(draft, &object); err != nil {
		return nil, err
	}
	object["revision"], err = json.Marshal(next)
	if err != nil {
		return nil, err
	}
	return json.Marshal(object)
}
