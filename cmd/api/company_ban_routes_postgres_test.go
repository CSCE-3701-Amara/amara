package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authdatabase "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

func TestManagedCompanyBanRoutesApplyProductionPostingEffectsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()

	var adminID, companyID string
	if err := pool.QueryRow(ctx, `INSERT INTO auth_system_administrators (email, password_hash, salt)
		VALUES (gen_random_uuid()::text || '@example.test', '', '') RETURNING id::text`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO companies (id, email, password_hash, salt, legal_name, approved)
		VALUES (gen_random_uuid(), $1, '', '', 'Ban route fixture', true) RETURNING id::text`, adminID+"@example.test").Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO job_postings (id, company_id, title, status, application_deadline)
		VALUES (gen_random_uuid(), $1::uuid, 'Ban route posting', 'published', now() + interval '1 day')`, companyID); err != nil {
		t.Fatal(err)
	}
	repo, err := authdatabase.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the same callback wiring used by API startup.
	configureCompanyBanPostingEffects(repo)
	token := "company-ban-api-" + adminID
	if err := repo.CreateSession(ctx, ports.Session{
		AccountID: adminID, AccountType: domain.AccountTypeSystemAdmin,
		Token: token, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerManagedAccountRoutes(router.Group("/v1"), repo, nil)

	action := func(name string, wantBanned bool) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"action": name, "reason": "integration fixture"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/admin/accounts/company/"+companyID+"/actions", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s company action returned %d: %s", name, rec.Code, rec.Body.String())
		}
		var account domain.ManagedAccount
		if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil ||
			!account.CompanyBanAvailable || account.Banned == nil || *account.Banned != wantBanned {
			t.Fatalf("%s company action returned unexpected account: %s (%v)", name, rec.Body.String(), err)
		}
	}
	assertState := func(wantBanned bool, wantStatus string, wantBanArchive bool) {
		t.Helper()
		var banned, archivedByBan bool
		var status string
		if err := pool.QueryRow(ctx, `SELECT c.banned, j.status, j.archived_by_company_ban
			FROM companies c JOIN job_postings j ON j.company_id = c.id WHERE c.id = $1::uuid`, companyID).
			Scan(&banned, &status, &archivedByBan); err != nil {
			t.Fatal(err)
		}
		if banned != wantBanned || status != wantStatus || archivedByBan != wantBanArchive {
			t.Fatalf("company/posting state = banned:%t status:%q archived_by_ban:%t; want %t %q %t",
				banned, status, archivedByBan, wantBanned, wantStatus, wantBanArchive)
		}
	}

	action("ban", true)
	assertState(true, "archived", true)
	action("unban", false)
	assertState(false, "published", false)
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM auth_account_administration_events
		WHERE administrator_id = $1::uuid AND account_id = $2::uuid AND account_type = 'company'`, adminID, companyID).Scan(&events); err != nil || events != 2 {
		t.Fatalf("company administration event count = %d, %v", events, err)
	}
}
