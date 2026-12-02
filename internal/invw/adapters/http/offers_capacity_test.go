package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/gin-gonic/gin"
)

func TestMissingOfferCapacityIdentifiesPostingAndResolution(t *testing.T) {
	gin.SetMode(gin.TestMode)
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	const posting = "7c78bfd3-ac2b-47c7-a4ca-3a938d8f0464"
	writeOfferResult(ctx, http.StatusCreated, nil, &domain.OfferCapacityUnavailableError{PostingID: posting})
	var problem struct{ Code, Detail, PostingID string }
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusServiceUnavailable || problem.Code != "offer_capacity_unavailable" || problem.PostingID != posting || !strings.Contains(problem.Detail, "open positions") {
		t.Fatalf("missing capacity response: %d %s", response.Code, response.Body)
	}
}
