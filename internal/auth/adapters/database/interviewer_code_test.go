package database_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type invitationSession struct{}

func (invitationSession) ValidateSession(_ context.Context, token string) (ports.Identity, error) {
	if token == "candidate" {
		return ports.Identity{AccountType: domain.AccountTypeCandidate}, nil
	}
	if token == "interviewer" {
		return ports.Identity{AccountType: domain.AccountTypeInterviewer}, nil
	}
	if token == "invalid" {
		return ports.Identity{}, domain.ErrInvalidSession
	}
	return ports.Identity{AccountID: token, CompanyID: token, AccountType: domain.AccountTypeCompany}, nil
}

type invitationChecker struct{}

func (invitationChecker) IsCompromised(context.Context, string) (bool, error) { return false, nil }

type invitationMailbox struct{ recipients []string }

func (m *invitationMailbox) SendVerificationCode(_ context.Context, recipient, _ string) error {
	m.recipients = append(m.recipients, recipient)
	return nil
}

func TestCompanyInterviewerCodeSignupPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	repo, err := database.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	var owner, other string
	for _, item := range []struct {
		email string
		id    *string
	}{{"owner@example.test", &owner}, {"other@example.test", &other}} {
		if err := pool.QueryRow(ctx, `INSERT INTO companies(id,legal_name,email,password_hash,salt,approved) VALUES(gen_random_uuid(),'Company',$1,'','',true) RETURNING id::text`, item.email).Scan(item.id); err != nil {
			t.Fatal(err)
		}
	}
	mailbox := &invitationMailbox{}
	registration, err := application.NewRegistrationService(repo, invitationChecker{}, mailbox)
	if err != nil {
		t.Fatal(err)
	}
	registrationHandler, err := authhttp.NewRegistrationHandler(registration)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	authhttp.NewInterviewerCodeHandler(application.NewInterviewerCodeService(repo), invitationSession{}).RegisterRoutes(router.Group("/v1"))
	registrationHandler.RegisterRoutes(router.Group("/v1"))
	request := func(path, token string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, r)
		return response
	}
	const codePath = "/v1/companies/me/interviewer-code"
	for _, item := range []struct {
		token  string
		status int
	}{{"", 401}, {"invalid", 401}, {"candidate", 403}, {"interviewer", 403}} {
		if result := request(codePath, item.token, nil); result.Code != item.status {
			t.Fatalf("unauthorized issuance: token=%q status=%d", item.token, result.Code)
		}
	}
	generate := func(company string) string {
		t.Helper()
		result := request(codePath, company, nil)
		if result.Code != http.StatusCreated || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("code status=%d body=%s", result.Code, result.Body.String())
		}
		var response struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(response.Code, "AMARA-") || len(response.Code) != 38 {
			t.Fatal("invalid invitation code format")
		}
		var stored []byte
		if err := pool.QueryRow(ctx, `SELECT registration_secret_hash FROM companies WHERE id=$1::uuid`, company).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(response.Code))
		if !bytes.Equal(stored, digest[:]) {
			t.Fatal("invitation code was not stored as a digest")
		}
		return response.Code
	}
	first, otherCode := generate(owner), generate(other)
	signup := func(email, code string, want int) {
		t.Helper()
		result := request("/v1/auth/registrations", "", map[string]string{"accountType": "interviewer", "firstName": "New", "lastName": "Interviewer", "email": email, "password": "a unique safe password", "companySecret": code})
		if result.Code != want {
			t.Fatalf("signup status=%d want=%d body=%s", result.Code, want, result.Body.String())
		}
	}
	signup("joined@example.test", "  "+first+"  ", http.StatusCreated)
	var companyID, status string
	if err := pool.QueryRow(ctx, `SELECT company_id::text,account_status FROM interviewers WHERE email='joined@example.test'`).Scan(&companyID, &status); err != nil {
		t.Fatal(err)
	}
	if companyID != owner || status != domain.PendingVerification || len(mailbox.recipients) != 1 {
		t.Fatal("interviewer signup did not associate with the company and require verification")
	}
	second := generate(owner)
	if second == first {
		t.Fatal("code rotation reused the code")
	}
	signup("rejected@example.test", first, http.StatusUnprocessableEntity)
	signup("wrong@example.test", "wrong-code", http.StatusUnprocessableEntity)
	signup("second@example.test", second, http.StatusCreated)
	if id, err := repo.FindApprovedCompanyBySecret(ctx, otherCode); err != nil || id != other {
		t.Fatal("rotation affected another company's invitation code")
	}
	if err := pool.QueryRow(ctx, `SELECT company_id::text FROM interviewers WHERE email='joined@example.test'`).Scan(&companyID); err != nil || companyID != owner {
		t.Fatal("rotation changed an existing interviewer association")
	}
	var rejected int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM interviewers WHERE email IN ('rejected@example.test','wrong@example.test')`).Scan(&rejected); err != nil || rejected != 0 {
		t.Fatal("invalid code created an interviewer")
	}

	for _, state := range []string{"pending", "banned", "deleted", "deactivated"} {
		t.Run(state, func(t *testing.T) {
			var id string
			if err := pool.QueryRow(ctx, `INSERT INTO companies(id,legal_name,email,password_hash,salt,approved,banned,deleted_at,deactivated_at) VALUES(gen_random_uuid(),'Unavailable',$1,'','',$2,$3,CASE WHEN $4 THEN now() END,CASE WHEN $5 THEN now() END) RETURNING id::text`, state+"@example.test", state != "pending", state == "banned", state == "deleted", state == "deactivated").Scan(&id); err != nil {
				t.Fatal(err)
			}
			if result := request(codePath, id, nil); result.Code != http.StatusForbidden {
				t.Fatalf("unavailable company generated code: %d", result.Code)
			}
		})
	}
	if _, err := pool.Exec(ctx, `UPDATE companies SET banned=true WHERE id=$1::uuid`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.FindApprovedCompanyBySecret(ctx, second); !errors.Is(err, domain.ErrCompanyNotFound) {
		t.Fatal("banned company's code remained valid")
	}
}
