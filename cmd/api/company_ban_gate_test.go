package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	authdb "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestCompanyBanUnavailableWithoutPostingEffectsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const (
		adminID   = "00000000-0000-4000-8000-000000000001"
		companyID = "00000000-0000-4000-8000-000000000002"
	)
	if _, err := pool.Exec(ctx, `
		INSERT INTO auth_system_administrators (id, email, password_hash, salt)
		VALUES ('00000000-0000-4000-8000-000000000001', 'admin@example.test', '', '');
		INSERT INTO companies (id, legal_name, email, password_hash, salt, approved)
		VALUES ('00000000-0000-4000-8000-000000000002', 'Test employer', 'company@example.test', '', '', true);
	`); err != nil {
		t.Fatal(err)
	}
	repo, err := authdb.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []authports.Session{
		{AccountID: adminID, AccountType: authdomain.AccountTypeSystemAdmin, Token: "admin", ExpiresAt: time.Now().Add(time.Hour)},
		{AccountID: companyID, AccountType: authdomain.AccountTypeCompany, Token: "company", ExpiresAt: time.Now().Add(time.Hour)},
	} {
		if err := repo.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}

	router := gin.New()
	authhttp.RegisterManagedAccountRoutes(router.Group("/v1"), repo, repo, nil)
	accountPath := "/v1/admin/accounts/company/" + companyID
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "amara_session", Value: "admin"})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	var account authdomain.ManagedAccount
	data := request(http.MethodGet, accountPath, "", http.StatusOK)
	if err := json.Unmarshal(data, &account); err != nil || account.ID != companyID || account.CompanyBanAvailable {
		t.Fatalf("unavailable account projection: %s (%v)", data, err)
	}
	for _, action := range []string{"ban", "unban"} {
		data := request(http.MethodPost, accountPath+"/actions", `{"action":"`+action+`","reason":"fixture"}`, http.StatusServiceUnavailable)
		var problem struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(data, &problem); err != nil || problem.Code != "company_ban_unavailable" {
			t.Fatalf("%s: unexpected problem %s (%v)", action, data, err)
		}
	}

	if _, err := repo.ValidateSession(ctx, "company"); err != nil {
		t.Fatalf("unavailable ban revoked the company session: %v", err)
	}
	var banned bool
	var events int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(banned, false),
		(SELECT count(*) FROM auth_account_administration_events WHERE account_id = $1::uuid)
		FROM companies WHERE id = $1::uuid`, companyID).Scan(&banned, &events); err != nil || banned || events != 0 {
		t.Fatalf("unavailable actions changed account or audit data: banned=%t events=%d (%v)", banned, events, err)
	}
}
