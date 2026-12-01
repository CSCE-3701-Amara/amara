package http

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/gin-gonic/gin"
)

type codingRecommendationInput struct {
	Skills               []string       `json:"skills"`
	DifficultyMix        map[string]int `json:"difficulty_mix"`
	ConfirmThirdPartyUse bool           `json:"confirmThirdPartyUse"`
}

type behavioralDraftInput struct {
	ports.BehavioralDraftRequest
	ConfirmThirdPartyUse bool `json:"confirmThirdPartyUse"`
}

func (h *ModuleHandler) draftBehavioralQuestions(c *gin.Context) {
	if h.assistance == nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI assistance is disabled. You can continue writing and saving questions manually.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32768)
	var input behavioralDraftInput
	if c.ShouldBindJSON(&input) != nil || !input.ConfirmThirdPartyUse || normalizeBehavioralRequest(&input.BehavioralDraftRequest) != nil {
		writeError(c, http.StatusUnprocessableEntity, "invalid_behavioral_draft_request", "Provide role context, one to eight competencies, a difficulty, one or more supported formats, a count from one to five, and confirm that this context may be sent to Google Gemini.")
		return
	}
	request := input.BehavioralDraftRequest
	proposals, err := h.assistance.DraftBehavioralQuestions(c.Request.Context(), request)
	if err != nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI could not draft questions right now. Your manual question editor is still available.")
		return
	}
	if !validBehavioralProposals(request, proposals) {
		writeError(c, http.StatusBadGateway, "ai_assistance_invalid_output", "AI returned an incomplete or invalid question draft. No question was saved.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"schemaVersion": "v1", "proposals": proposals})
}

func (h *ModuleHandler) recommendCodingProblems(c *gin.Context) {
	if h.assistance == nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI assistance is disabled. You can continue selecting coding questions manually.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var input codingRecommendationInput
	if c.ShouldBindJSON(&input) != nil || !input.ConfirmThirdPartyUse || normalizeCodingRecommendationInput(&input) != nil {
		writeError(c, http.StatusUnprocessableEntity, "invalid_coding_recommendation_request", "Provide one to eight skills and a difficulty mix totaling one to five questions, and confirm that these criteria may be sent to Google Gemini.")
		return
	}
	identity, _ := authhttp.Identity(c)
	items, err := h.repo.PublishedCodingQuestions(c.Request.Context(), identity.CompanyID)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "question_bank_unavailable", "Published coding questions could not be loaded.")
		return
	}
	candidates := rankCodingCandidates(items, input.Skills, input.DifficultyMix, 100)
	if len(candidates) == 0 {
		writeError(c, http.StatusUnprocessableEntity, "no_eligible_coding_questions", "Publish coding questions in the requested difficulty levels before asking for recommendations.")
		return
	}
	availableByDifficulty := make(map[string]int, len(input.DifficultyMix))
	for _, candidate := range candidates {
		availableByDifficulty[candidate.Difficulty]++
	}
	for difficulty, required := range input.DifficultyMix {
		if availableByDifficulty[difficulty] < required {
			writeError(c, http.StatusUnprocessableEntity, "insufficient_coding_questions", "Publish enough coding questions at each requested difficulty before asking for recommendations.")
			return
		}
	}
	request := ports.CodingSelectionRequest{
		SchemaVersion: "v1", Skills: input.Skills, DifficultyMix: input.DifficultyMix,
		EligibleProblems:   candidates,
		EligibleVersionIDs: make([]string, 0, len(candidates)),
	}
	allowed := make(map[string]database.QuestionVersion, len(candidates))
	for _, item := range items {
		id := codingQuestionVersionID(item)
		if _, exists := allowed[id]; exists {
			continue
		}
		for _, candidate := range candidates {
			if candidate.QuestionVersionID == id {
				allowed[id] = item
				request.EligibleVersionIDs = append(request.EligibleVersionIDs, id)
				break
			}
		}
	}
	proposals, err := h.assistance.RecommendCodingProblems(c.Request.Context(), request)
	if err != nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI could not recommend coding problems right now. Your manual question bank remains available.")
		return
	}
	if !validCodingRecommendationsForMix(proposals, allowed, input.DifficultyMix) {
		writeError(c, http.StatusBadGateway, "ai_assistance_invalid_output", "AI returned an invalid recommendation. No question was added to your module.")
		return
	}
	results := make([]gin.H, 0, len(proposals))
	for _, proposal := range proposals {
		item := allowed[proposal.QuestionVersionID]
		results = append(results, gin.H{
			"questionVersionId": proposal.QuestionVersionID,
			"id":                item.ID, "revision": item.Revision, "title": item.Title,
			"reason": strings.TrimSpace(proposal.Reason),
		})
	}
	c.JSON(http.StatusOK, gin.H{"schemaVersion": "v1", "recommendations": results})
}

func normalizeBehavioralRequest(request *ports.BehavioralDraftRequest) error {
	request.SchemaVersion = "v1"
	request.RoleContext = strings.TrimSpace(request.RoleContext)
	if request.RoleContext == "" || utf8.RuneCountInString(request.RoleContext) > 1500 || request.Count < 1 || request.Count > 5 {
		return errInvalidAssistanceRequest
	}
	if request.Difficulty != "easy" && request.Difficulty != "medium" && request.Difficulty != "hard" {
		return errInvalidAssistanceRequest
	}
	if len(request.Competencies) < 1 || len(request.Competencies) > 8 || len(request.Formats) < 1 || len(request.Formats) > 2 {
		return errInvalidAssistanceRequest
	}
	competencies := make(map[string]struct{}, len(request.Competencies))
	for index, competency := range request.Competencies {
		competency = strings.TrimSpace(competency)
		if competency == "" || utf8.RuneCountInString(competency) > 80 {
			return errInvalidAssistanceRequest
		}
		key := strings.ToLower(competency)
		if _, duplicate := competencies[key]; duplicate {
			return errInvalidAssistanceRequest
		}
		competencies[key] = struct{}{}
		request.Competencies[index] = competency
	}
	formats := make(map[string]struct{}, len(request.Formats))
	for index, format := range request.Formats {
		format = strings.TrimSpace(format)
		if format != "short_text" && format != "long_text" {
			return errInvalidAssistanceRequest
		}
		if _, duplicate := formats[format]; duplicate {
			return errInvalidAssistanceRequest
		}
		formats[format] = struct{}{}
		request.Formats[index] = format
	}
	return nil
}

func validBehavioralProposals(request ports.BehavioralDraftRequest, proposals []ports.BehavioralQuestionProposal) bool {
	if len(proposals) != request.Count {
		return false
	}
	competencies := make(map[string]struct{}, len(request.Competencies))
	formats := make(map[string]struct{}, len(request.Formats))
	for _, competency := range request.Competencies {
		competencies[strings.ToLower(competency)] = struct{}{}
	}
	for _, format := range request.Formats {
		formats[format] = struct{}{}
	}
	prompts := make(map[string]struct{}, len(proposals))
	for _, proposal := range proposals {
		prompt := strings.ToLower(strings.TrimSpace(proposal.Prompt))
		if prompt == "" || utf8.RuneCountInString(proposal.Prompt) > 2000 ||
			utf8.RuneCountInString(proposal.ReviewerGuidance) > 4000 || len(proposal.EvaluationCriteria) == 0 || len(proposal.EvaluationCriteria) > 8 {
			return false
		}
		if _, duplicate := prompts[prompt]; duplicate {
			return false
		}
		prompts[prompt] = struct{}{}
		if _, ok := formats[proposal.Format]; !ok {
			return false
		}
		if _, ok := competencies[strings.ToLower(strings.TrimSpace(proposal.Competency))]; !ok {
			return false
		}
		for _, criterion := range proposal.EvaluationCriteria {
			if strings.TrimSpace(criterion) == "" || utf8.RuneCountInString(criterion) > 300 {
				return false
			}
		}
	}
	return true
}

func normalizeCodingRecommendationInput(input *codingRecommendationInput) error {
	if len(input.Skills) < 1 || len(input.Skills) > 8 || len(input.DifficultyMix) == 0 || len(input.DifficultyMix) > 3 {
		return errInvalidAssistanceRequest
	}
	seen := map[string]struct{}{}
	for index, skill := range input.Skills {
		skill = strings.TrimSpace(skill)
		if skill == "" || utf8.RuneCountInString(skill) > 80 {
			return errInvalidAssistanceRequest
		}
		key := strings.ToLower(skill)
		if _, duplicate := seen[key]; duplicate {
			return errInvalidAssistanceRequest
		}
		seen[key] = struct{}{}
		input.Skills[index] = skill
	}
	total := 0
	for difficulty, count := range input.DifficultyMix {
		if difficulty != "easy" && difficulty != "medium" && difficulty != "hard" || count < 0 {
			return errInvalidAssistanceRequest
		}
		total += count
	}
	if total < 1 || total > 5 {
		return errInvalidAssistanceRequest
	}
	return nil
}

func validCodingRecommendations(proposals []ports.CodingProblemProposal, allowed map[string]database.QuestionVersion, max int) bool {
	if len(proposals) == 0 || len(proposals) > max {
		return false
	}
	seen := make(map[string]struct{}, len(proposals))
	for _, proposal := range proposals {
		if _, ok := allowed[proposal.QuestionVersionID]; !ok || strings.TrimSpace(proposal.Reason) == "" || utf8.RuneCountInString(proposal.Reason) > 500 {
			return false
		}
		if _, duplicate := seen[proposal.QuestionVersionID]; duplicate {
			return false
		}
		seen[proposal.QuestionVersionID] = struct{}{}
	}
	return true
}

func validCodingRecommendationsForMix(proposals []ports.CodingProblemProposal, allowed map[string]database.QuestionVersion, difficultyMix map[string]int) bool {
	expected := 0
	for _, count := range difficultyMix {
		expected += count
	}
	if len(proposals) != expected || !validCodingRecommendations(proposals, allowed, expected) {
		return false
	}
	actual := make(map[string]int, len(difficultyMix))
	for _, proposal := range proposals {
		difficulty := strings.ToLower(strings.TrimSpace(allowed[proposal.QuestionVersionID].Definition.Difficulty))
		if difficulty == "" {
			difficulty = "medium"
		}
		actual[difficulty]++
	}
	for difficulty, required := range difficultyMix {
		if actual[difficulty] != required {
			return false
		}
	}
	return true
}

func rankCodingCandidates(items []database.QuestionVersion, skills []string, difficultyMix map[string]int, limit int) []ports.CodingProblemCandidate {
	type ranked struct {
		candidate ports.CodingProblemCandidate
		score     int
	}
	rankedItems := make([]ranked, 0, len(items))
	for _, item := range items {
		question := item.Definition
		if question.Format != "code" || strings.TrimSpace(question.Prompt) == "" {
			continue
		}
		itemSkills := append([]string(nil), item.Tags...)
		if skill := strings.TrimSpace(question.Amara); skill != "" {
			itemSkills = append(itemSkills, skill)
		}
		if skill := strings.TrimSpace(question.Competency); skill != "" {
			itemSkills = append(itemSkills, skill)
		}
		score := 0
		for _, requested := range skills {
			for _, candidateSkill := range itemSkills {
				if strings.EqualFold(requested, candidateSkill) || strings.Contains(strings.ToLower(candidateSkill), strings.ToLower(requested)) || strings.Contains(strings.ToLower(requested), strings.ToLower(candidateSkill)) {
					score += 2
				}
			}
			if strings.Contains(strings.ToLower(question.Prompt), strings.ToLower(requested)) {
				score++
			}
		}
		difficulty := strings.ToLower(strings.TrimSpace(question.Difficulty))
		if difficulty == "" {
			difficulty = "medium"
		}
		if difficultyMix[difficulty] < 1 {
			continue
		}
		rankedItems = append(rankedItems, ranked{candidate: ports.CodingProblemCandidate{
			QuestionVersionID: codingQuestionVersionID(item), Title: item.Title,
			Prompt: truncateRunes(question.Prompt, 2500), Difficulty: difficulty, Skills: itemSkills,
		}, score: score})
	}
	sort.SliceStable(rankedItems, func(i, j int) bool { return rankedItems[i].score > rankedItems[j].score })
	if len(rankedItems) > limit {
		quotas := make(map[string]int, len(difficultyMix))
		for difficulty, required := range difficultyMix {
			quotas[difficulty] = max(required, 10)
		}
		selected := make(map[string]struct{}, limit)
		selectedByDifficulty := make(map[string]int, len(difficultyMix))
		stratified := make([]ranked, 0, limit)
		for _, item := range rankedItems {
			difficulty := item.candidate.Difficulty
			if selectedByDifficulty[difficulty] >= quotas[difficulty] {
				continue
			}
			stratified = append(stratified, item)
			selected[item.candidate.QuestionVersionID] = struct{}{}
			selectedByDifficulty[difficulty]++
		}
		for _, item := range rankedItems {
			if len(stratified) == limit {
				break
			}
			if _, exists := selected[item.candidate.QuestionVersionID]; exists {
				continue
			}
			stratified = append(stratified, item)
		}
		rankedItems = stratified
	}
	result := make([]ports.CodingProblemCandidate, 0, len(rankedItems))
	for _, item := range rankedItems {
		result = append(result, item.candidate)
	}
	return result
}

func codingQuestionVersionID(item database.QuestionVersion) string {
	return item.ID + ":" + strconv.Itoa(item.Revision)
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

type invalidAssistanceRequest struct{}

func (invalidAssistanceRequest) Error() string { return "invalid assessment assistance request" }

var errInvalidAssistanceRequest error = invalidAssistanceRequest{}
