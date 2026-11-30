package http

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func (h *AssessmentHandler) saveRecording(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	question, ok := assessmentID(c, "questionId")
	if !ok {
		return
	}
	kind, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || (kind != "video/webm" && kind != "video/mp4") {
		writeError(c, 415, "invalid_recording", "Use a WebM or MP4 recording.")
		return
	}
	size, err := strconv.ParseInt(c.GetHeader("X-Recording-Size"), 10, 64)
	if err != nil || size < 1 || size > 25<<20 {
		writeError(c, 400, "invalid_recording_size", "A valid recording size is required.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 25<<20)
	content, err := io.ReadAll(c.Request.Body)
	if err != nil || len(content) == 0 {
		writeError(c, 413, "invalid_recording", "Recordings must be between 1 byte and 25 MB.")
		return
	}
	if int64(len(content)) != size {
		writeError(c, 400, "incomplete_recording", "Recording upload was incomplete. Please try again.")
		return
	}
	identity, _ := authhttp.Identity(c)
	id, err := h.repo.SaveRecording(c.Request.Context(), identity.AccountID, attempt, question, kind, content)
	writeAssessment(c, gin.H{"videoUrl": "/v1/assessment-recordings/" + id}, err)
}
func (h *AssessmentHandler) recording(c *gin.Context) {
	id, ok := assessmentID(c, "recordingId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	var content []byte
	var kind string
	var err error
	switch identity.AccountType {
	case authdomain.AccountTypeCandidate, authdomain.AccountTypeCompany:
		content, kind, err = h.repo.Recording(c.Request.Context(), identity.AccountID, identity.CompanyID, id)
	case authdomain.AccountTypeInterviewer:
		content, kind, err = h.repo.AssignedRecording(c.Request.Context(), identity.AccountID, identity.CompanyID, id)
	default:
		writeError(c, 404, "recording_not_found", "Recording unavailable.")
		return
	}
	if err != nil {
		writeError(c, 404, "recording_not_found", "Recording unavailable.")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, kind, content)
}
