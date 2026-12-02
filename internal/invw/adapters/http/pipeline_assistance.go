package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/gin-gonic/gin"
)

type pipelineAIDraftInput struct {
	Instructions         string   `json:"instructions"`
	SeniorityLevels      []string `json:"seniorityLevels"`
	InterviewerIDs       []string `json:"interviewerIds"`
	ConfirmThirdPartyUse bool     `json:"confirmThirdPartyUse"`
}

func (h *PipelineHandler) draftGraphWithAI(c *gin.Context) {
	if h.assistance == nil || h.modules == nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI pipeline drafting is disabled. You can continue designing this graph manually.")
		return
	}
	postingID, ok := pipelineID(c, "id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input pipelineAIDraftInput
	if c.ShouldBindJSON(&input) != nil || !input.ConfirmThirdPartyUse || !validSeniorityLevels(input.SeniorityLevels) || len(input.InterviewerIDs) > 10 || !normalizeIDs(input.InterviewerIDs) || utf8.RuneCountInString(strings.TrimSpace(input.Instructions)) > 1500 {
		writeError(c, http.StatusUnprocessableEntity, "invalid_ai_pipeline_request", "Choose valid seniority levels and interviewers, keep extra instructions under 1,500 characters, and confirm that the job listing and module details may be sent to Google Gemini.")
		return
	}
	identity, _ := authhttp.Identity(c)
	pipeline, err := h.repo.Get(c.Request.Context(), identity.CompanyID, postingID)
	if err != nil {
		writePipelineResult(c, http.StatusOK, nil, err)
		return
	}
	if pipeline.Published {
		writeError(c, http.StatusConflict, "pipeline_locked", "Create an unpublished pipeline draft before asking AI to design its graph.")
		return
	}
	listing, err := h.repo.ListingContext(c.Request.Context(), identity.CompanyID, postingID)
	if err != nil {
		var invalid *domain.InvalidPipelineError
		if errors.As(err, &invalid) {
			writeError(c, http.StatusUnprocessableEntity, "listing_description_required", invalid.Reason)
		} else {
			writePipelineResult(c, http.StatusOK, nil, err)
		}
		return
	}
	if utf8.RuneCountInString(listing.Description) > 20000 {
		writeError(c, http.StatusUnprocessableEntity, "listing_description_too_long", "Shorten the job description to 20,000 characters or fewer before generating a graph.")
		return
	}
	if err := h.repo.ValidateDraftInterviewers(c.Request.Context(), identity.CompanyID, input.InterviewerIDs); err != nil {
		var invalid *domain.InvalidPipelineError
		if errors.As(err, &invalid) {
			writeError(c, http.StatusUnprocessableEntity, "invalid_interviewers", invalid.Reason)
		} else {
			writePipelineResult(c, http.StatusOK, nil, err)
		}
		return
	}
	modules, err := h.modules.List(c.Request.Context(), identity.CompanyID, false)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "AI pipeline module catalog failed", "error", err)
		writeError(c, http.StatusInternalServerError, "module_catalog_unavailable", "Assessment modules could not be loaded for the AI draft.")
		return
	}
	if len(modules) == 0 && len(input.InterviewerIDs) == 0 {
		writeError(c, http.StatusServiceUnavailable, "module_catalog_unavailable", "The starter assessment catalog is unavailable. Please try again after the catalog has been restored.")
		return
	}
	if len(input.SeniorityLevels) == 0 {
		postingLevel := strings.TrimSpace(listing.SeniorityLevel)
		if postingLevel == "" || !validSeniorityLevels([]string{postingLevel}) {
			postingLevel = "Appropriate for the role described in the listing"
		}
		input.SeniorityLevels = []string{postingLevel}
	}
	request := ports.PipelineDraftRequest{
		SchemaVersion: "v1", ListingTitle: listing.Title,
		ListingDescription:     listing.Description,
		DesignerInstructions:   strings.TrimSpace(input.Instructions),
		SeniorityLevels:        input.SeniorityLevels,
		LiveInterviewAvailable: len(input.InterviewerIDs) > 0,
	}
	moduleByID := make(map[string]database.ModuleSummary, len(modules))
	for index, module := range modules {
		if index == 100 {
			break
		}
		request.AvailableModules = append(request.AvailableModules, ports.PipelineModuleOption{
			ID: module.ID, Name: module.Name,
			Description: truncateText(strings.TrimSpace(module.Description), 500),
			Type:        module.Type,
		})
		moduleByID[module.ID] = module
	}
	proposal, err := h.assistance.DraftPipeline(c.Request.Context(), request)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "AI pipeline drafting failed", "error", err)
		if errors.Is(err, ports.ErrAssistanceQuotaExceeded) {
			writeError(c, http.StatusServiceUnavailable, "ai_quota_exhausted", "The AI provider's request quota has been reached. Wait for the quota to reset or ask your administrator to check the AI project's billing and quota. Your current graph was not changed.")
			return
		}
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI could not draft the pipeline right now. Your current graph was not changed.")
		return
	}
	graph, err := buildAIPipelineGraph(proposal, moduleByID, input.InterviewerIDs, time.Now().UTC())
	if err != nil {
		writeError(c, http.StatusBadGateway, "ai_assistance_invalid_output", "AI returned a graph that could not be safely used. Your current graph was not changed.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"schemaVersion": "v1", "summary": truncateText(strings.TrimSpace(proposal.Summary), 500),
		"graph": graph,
	})
}

func validSeniorityLevels(levels []string) bool {
	if len(levels) > 8 {
		return false
	}
	seen := map[string]struct{}{}
	for index, level := range levels {
		level = strings.TrimSpace(level)
		if level == "" || utf8.RuneCountInString(level) > 80 {
			return false
		}
		key := strings.ToLower(level)
		if _, exists := seen[key]; exists {
			return false
		}
		seen[key] = struct{}{}
		levels[index] = level
	}
	return true
}

func buildAIPipelineGraph(proposal ports.PipelineGraphProposal, available map[string]database.ModuleSummary, interviewerIDs []string, now time.Time) (domain.Graph, error) {
	if len(proposal.Stages) < 2 || len(proposal.Stages) > 8 || len(proposal.Links) < 1 || len(proposal.Links) > 20 {
		return domain.Graph{}, errors.New("AI pipeline proposal is outside graph limits")
	}
	graph := domain.Graph{Stages: make([]domain.Stage, 0, len(proposal.Stages)), Links: make([]domain.Link, 0, len(proposal.Links))}
	names := make(map[string]struct{}, len(proposal.Stages))
	for index, draft := range proposal.Stages {
		name := strings.TrimSpace(draft.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return domain.Graph{}, errors.New("AI stage name is invalid")
		}
		key := strings.ToLower(name)
		if _, exists := names[key]; exists {
			return domain.Graph{}, errors.New("AI stage names must be unique")
		}
		names[key] = struct{}{}
		stage := domain.Stage{
			ID: "ai-stage-" + string(rune('1'+index)), Name: name, Type: draft.Type,
			Rule: "manual", Below: "hold",
			X: float64(80 + index*260), Y: float64(120 + (index%2)*180),
			OpensAt:  now.Add(time.Duration(index*7+1) * 24 * time.Hour),
			Deadline: now.Add(time.Duration(index*7+8) * 24 * time.Hour),
		}
		switch draft.Type {
		case domain.AssessmentStage:
			if len(draft.ModuleIDs) == 0 || len(draft.ModuleIDs) > 3 || !normalizeIDs(draft.ModuleIDs) {
				return domain.Graph{}, errors.New("AI assessment stage has invalid module references")
			}
			seenModules := map[string]struct{}{}
			for _, moduleID := range draft.ModuleIDs {
				if _, exists := available[moduleID]; !exists {
					return domain.Graph{}, errors.New("AI assessment stage referenced a module outside this company")
				}
				if _, exists := seenModules[moduleID]; exists {
					return domain.Graph{}, errors.New("AI assessment stage contains a duplicate module")
				}
				seenModules[moduleID] = struct{}{}
			}
			stage.ModuleIDs = append([]string(nil), draft.ModuleIDs...)
			stage.GraderIDs = append([]string(nil), interviewerIDs...)
		case domain.LiveInterviewStage:
			if len(interviewerIDs) == 0 || len(draft.ModuleIDs) != 0 || len(draft.Competencies) == 0 || len(draft.Competencies) > 6 {
				return domain.Graph{}, errors.New("AI interview stage is incomplete")
			}
			minutes := draft.InterviewMinutes
			if minutes == 0 {
				minutes = 45
			}
			if minutes < 15 || minutes > 120 {
				return domain.Graph{}, errors.New("AI interview duration is invalid")
			}
			amarat := make([]domain.Amara, 0, len(draft.Competencies))
			rubric := make([]domain.Criterion, 0, len(draft.Competencies))
			seenCompetencies := map[string]struct{}{}
			for _, value := range draft.Competencies {
				competency := strings.TrimSpace(value)
				if competency == "" || utf8.RuneCountInString(competency) > 80 {
					return domain.Graph{}, errors.New("AI interview competency is invalid")
				}
				key := strings.ToLower(competency)
				if _, exists := seenCompetencies[key]; exists {
					return domain.Graph{}, errors.New("AI interview competencies must be unique")
				}
				seenCompetencies[key] = struct{}{}
				amarat = append(amarat, domain.Amara{
					Name: competency, Crest: "speech", Domain: "Interview",
					Description: "Evidence of " + competency + " in the role context.",
				})
				rubric = append(rubric, domain.Criterion{
					Description: "Uses specific examples to demonstrate " + competency + " at the target seniority level.",
					Amara:       competency,
				})
			}
			stage.Interview = &domain.LiveInterview{
				Behavioral: true, DurationMinutes: minutes,
				InterviewerIDs: append([]string(nil), interviewerIDs...),
				Threshold:      nil, Rubric: rubric, Amarat: amarat,
			}
		default:
			return domain.Graph{}, errors.New("AI stage type is unsupported")
		}
		graph.Stages = append(graph.Stages, stage)
	}
	seenLinks := map[domain.Link]struct{}{}
	for _, link := range proposal.Links {
		if link.FromIndex < 0 || link.FromIndex >= len(graph.Stages) || link.ToIndex < 0 || link.ToIndex >= len(graph.Stages) || link.FromIndex == link.ToIndex {
			return domain.Graph{}, errors.New("AI connection references an invalid stage")
		}
		converted := domain.Link{
			From: graph.Stages[link.FromIndex].ID,
			To:   graph.Stages[link.ToIndex].ID,
		}
		if _, exists := seenLinks[converted]; exists {
			return domain.Graph{}, errors.New("AI connections must be unique")
		}
		seenLinks[converted] = struct{}{}
		graph.Links = append(graph.Links, converted)
	}
	if !validAIPipelineTopology(graph) || graph.Validate() != nil {
		return domain.Graph{}, errors.New("AI pipeline topology or stage configuration is invalid")
	}
	return graph, nil
}

func validAIPipelineTopology(graph domain.Graph) bool {
	if len(graph.Stages) < 2 {
		return false
	}
	indices := make(map[string]int, len(graph.Stages))
	adjacency := make(map[string][]string, len(graph.Stages))
	incoming := make(map[string]int, len(graph.Stages))
	for _, stage := range graph.Stages {
		indices[stage.ID] = 1
	}
	for _, link := range graph.Links {
		adjacency[link.From] = append(adjacency[link.From], link.To)
		incoming[link.To]++
	}
	var root string
	for _, stage := range graph.Stages {
		if incoming[stage.ID] == 0 {
			if root != "" {
				return false
			}
			root = stage.ID
		}
	}
	if root == "" {
		return false
	}
	visited := map[string]struct{}{}
	pending := []string{root}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, exists := visited[id]; exists {
			continue
		}
		visited[id] = struct{}{}
		pending = append(pending, adjacency[id]...)
	}
	return len(visited) == len(indices)
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}
