package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type RegistrationHandler struct {
	service *application.RegistrationService
}

func NewRegistrationHandler(service *application.RegistrationService) (*RegistrationHandler, error) {
	if service == nil {
		return nil, errors.New("registration service must not be nil")
	}
	return &RegistrationHandler{service: service}, nil
}

// RegisterRoutes mounts account registration under the API version group.
func (h *RegistrationHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/auth/registrations", gin.WrapH(h))
}

// RegisterUnavailableRegistrationRoutes keeps the endpoint discoverable until
// verification delivery is configured. Reject before creating an account or
// verification challenge that cannot be delivered.
func RegisterUnavailableRegistrationRoutes(group *gin.RouterGroup) {
	group.POST("/auth/registrations", func(c *gin.Context) {
		writeProblem(c.Writer, http.StatusServiceUnavailable, "registration_unavailable", "Account registration is temporarily unavailable.")
		c.Abort()
	})
}

type registrationRequest struct {
	AccountType   domain.AccountType `json:"accountType"`
	Email         string             `json:"email"`
	Password      string             `json:"password"`
	FirstName     string             `json:"firstName"`
	LastName      string             `json:"lastName"`
	CompanySecret string             `json:"companySecret"`
}

type registrationResponse struct {
	ID          string             `json:"id"`
	AccountType domain.AccountType `json:"accountType"`
	Email       string             `json:"email"`
	Status      string             `json:"status"`
	CreatedAt   string             `json:"createdAt"`
}

type problemDetails struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	Code   string `json:"code,omitempty"`
}

func (h *RegistrationHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeProblem(writer, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var input registrationRequest
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return
	}
	account, err := h.service.Register(request.Context(), domain.Registration{
		AccountType: input.AccountType, Email: input.Email, Password: input.Password,
		FirstName: input.FirstName, LastName: input.LastName, CompanySecret: input.CompanySecret,
	})
	if err != nil {
		status, code := http.StatusInternalServerError, "internal_error"
		switch {
		case errors.Is(err, domain.ErrInvalidRegistration):
			status, code = http.StatusUnprocessableEntity, "invalid_registration"
		case errors.Is(err, domain.ErrEmailAlreadyExists):
			status, code = http.StatusConflict, "email_already_registered"
		case errors.Is(err, domain.ErrCompanyNotFound):
			status, code = http.StatusUnprocessableEntity, "company_association_not_verified"
		}
		detail := strings.TrimPrefix(err.Error(), "invalid registration: ")
		if errors.Is(err, domain.ErrCompanyNotFound) {
			detail = "The company invitation code is invalid or has been replaced. Ask your company for its current code."
		}
		if status >= http.StatusInternalServerError {
			slog.ErrorContext(request.Context(), "registration failed", "error", err)
			detail = "An internal server error occurred."
		}
		writeProblem(writer, status, code, detail)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(writer).Encode(registrationResponse{
		ID: account.ID, AccountType: account.Type, Email: account.Email,
		Status: account.Status, CreatedAt: account.CreatedAt,
	})
}

func writeProblem(writer http.ResponseWriter, status int, code, detail string) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(problemDetails{
		Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code, Detail: detail,
	})
}
