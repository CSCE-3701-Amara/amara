package domain

import (
	"fmt"
	"math"
)

type Link struct {
	From string `json:"fromStageId"`
	To   string `json:"toStageId"`
}
type Graph struct {
	Stages []Stage `json:"stages"`
	Links  []Link  `json:"links"`
}

// GraphStructureIssue identifies a structural problem without requiring stage
// configuration to be complete.
type GraphStructureIssue struct {
	Code    string
	Message string
	StageID string
	Link    *Link
}

func (g Graph) StructureIssues() []GraphStructureIssue {
	var issues []GraphStructureIssue
	if len(g.Stages) > 100 || len(g.Links) > 1000 {
		issues = append(issues, GraphStructureIssue{Code: "graph_limit", Message: "Graph exceeds 100 stages or 1000 connections"})
	}
	nodes := make(map[string]bool, len(g.Stages))
	for _, stage := range g.Stages {
		if math.IsNaN(stage.X) || math.IsNaN(stage.Y) || math.IsInf(stage.X, 0) || math.IsInf(stage.Y, 0) || stage.X < 0 || stage.Y < 0 || stage.X > 100000 || stage.Y > 100000 {
			issues = append(issues, GraphStructureIssue{Code: "stage_coordinates", Message: "Stage coordinates must be between 0 and 100000", StageID: stage.ID})
		}
		if stage.ID == "" || nodes[stage.ID] {
			issues = append(issues, GraphStructureIssue{Code: "stage_id", Message: "Stage keys must be unique", StageID: stage.ID})
		}
		if stage.ID != "" {
			nodes[stage.ID] = true
		}
	}
	adj := make(map[string][]string)
	indegree := make(map[string]int, len(nodes))
	edges := make(map[Link]bool, len(g.Links))
	for _, link := range g.Links {
		if !nodes[link.From] || !nodes[link.To] || link.From == link.To || edges[link] {
			invalid := link
			issues = append(issues, GraphStructureIssue{Code: "invalid_connection", Message: "Invalid or duplicate connection", Link: &invalid})
			continue
		}
		edges[link] = true
		adj[link.From] = append(adj[link.From], link.To)
		indegree[link.To]++
	}
	if len(g.Stages) > 1 && len(g.Links) == 0 {
		issues = append(issues, GraphStructureIssue{Code: "missing_connections", Message: "Connect the stages before saving"})
	}
	// Every stage must be reachable from at least one entry stage. This reports
	// isolated components even when another part of the graph is valid.
	reachable := make(map[string]bool, len(nodes))
	queue := make([]string, 0, len(nodes))
	for _, stage := range g.Stages {
		if stage.ID != "" && indegree[stage.ID] == 0 {
			queue = append(queue, stage.ID)
			reachable[stage.ID] = true
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, next := range adj[id] {
			if !reachable[next] {
				reachable[next] = true
				queue = append(queue, next)
			}
		}
	}
	for _, stage := range g.Stages {
		if stage.ID != "" && !reachable[stage.ID] {
			issues = append(issues, GraphStructureIssue{Code: "unreachable_stage", Message: "Stage is not reachable from an entry stage", StageID: stage.ID})
		}
	}

	// Strongly connected components identify every connection participating in a
	// cycle, including overlapping cycles. Invalid connections are excluded.
	index := 0
	indices := make(map[string]int, len(nodes))
	low := make(map[string]int, len(nodes))
	onStack := make(map[string]bool, len(nodes))
	components := make(map[string]int, len(nodes))
	var stack []string
	component := 0
	var visit func(string)
	visit = func(id string) {
		index++
		indices[id], low[id] = index, index
		stack = append(stack, id)
		onStack[id] = true
		for _, to := range adj[id] {
			if indices[to] == 0 {
				visit(to)
				if low[to] < low[id] {
					low[id] = low[to]
				}
			} else if onStack[to] && indices[to] < low[id] {
				low[id] = indices[to]
			}
		}
		if low[id] != indices[id] {
			return
		}
		component++
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			components[last] = component
			if last == id {
				break
			}
		}
	}
	for _, stage := range g.Stages {
		if stage.ID != "" && indices[stage.ID] == 0 {
			visit(stage.ID)
		}
	}
	reported := make(map[Link]bool)
	for _, link := range g.Links {
		if edges[link] && !reported[link] && components[link.From] == components[link.To] {
			cyclic := link
			issues = append(issues, GraphStructureIssue{Code: "cycle", Message: fmt.Sprintf("Connection from %s to %s creates a cycle", link.From, link.To), Link: &cyclic})
			reported[link] = true
		}
	}

	return issues
}

func (g Graph) Validate() error {
	if len(g.Stages) > 100 || len(g.Links) > 1000 {
		return &InvalidPipelineError{Reason: "Graph exceeds 100 stages or 1000 connections"}
	}
	if err := ValidateStages(g.Stages); err != nil {
		return err
	}
	if issues := g.StructureIssues(); len(issues) > 0 {
		return &InvalidPipelineError{Reason: issues[0].Message}
	}
	return nil
}
