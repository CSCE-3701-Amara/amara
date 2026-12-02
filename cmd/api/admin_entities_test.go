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
	authapp "github.com/CSCE-3701-Amara/amara/internal/auth/application"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	invwdb "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	invwhttp "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/http"
	jobdb "github.com/CSCE-3701-Amara/amara/internal/job/adapters/database"
	jobhttp "github.com/CSCE-3701-Amara/amara/internal/job/adapters/http"
	jobapp "github.com/CSCE-3701-Amara/amara/internal/job/application"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestAdminEntityManagementPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Postgres(t)
	const (
		company   = "00000000-0000-4000-8000-000000000001"
		foreign   = "00000000-0000-4000-8000-000000000002"
		adminID   = "00000000-0000-4000-8000-000000000003"
		candidate = "00000000-0000-4000-8000-000000000004"
	)
	_, err := pool.Exec(ctx, `
		INSERT INTO auth_system_administrators (id, email, password_hash, salt)
		VALUES ('00000000-0000-4000-8000-000000000003', 'admin@example.test', '', '');
		INSERT INTO companies (id, legal_name, email, password_hash, salt, approved)
		VALUES
			('00000000-0000-4000-8000-000000000001', 'Owner', 'owner@example.test', '', '', true),
			('00000000-0000-4000-8000-000000000002', 'Foreign', 'foreign@example.test', '', '', true);
		INSERT INTO candidates (id, name, email, password_hash, salt, account_status, created_at)
		VALUES ('00000000-0000-4000-8000-000000000004', 'Ada', 'ada@example.test', '', '', 'active', now());
	`)
	if err != nil {
		t.Fatal(err)
	}
	authRepo, err := authdb.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []authports.Session{
		{Token: "admin", AccountID: adminID, AccountType: authdomain.AccountTypeSystemAdmin, ExpiresAt: time.Now().Add(time.Hour)},
		{Token: "company", AccountID: company, AccountType: authdomain.AccountTypeCompany, ExpiresAt: time.Now().Add(time.Hour)},
	} {
		if err := authRepo.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
		if _, err := authRepo.ValidateSession(ctx, session.Token); err != nil {
			t.Fatalf("validate %s fixture session: %v", session.AccountType, err)
		}
	}
	profileRepo, err := authdb.NewProfileRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := authapp.NewProfileService(profileRepo)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := authhttp.NewProfileHandler(profile, authRepo)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	v1 := router.Group("/v1")
	authhttp.RegisterManagedAccountRoutes(v1, authRepo, authRepo, nil)
	admin := v1.Group("/admin", authhttp.SystemAdminAuth(authRepo))
	profiles.RegisterAdminRoutes(admin)
	jobhttp.NewPostingHandler(jobapp.NewPostingManagement(jobdb.NewPostingManagementRepository(pool)), nil).RegisterAdminRoutes(admin)
	invwhttp.NewModuleHandler(invwdb.NewModuleRepository(pool), authRepo).RegisterAdminRoutes(admin)

	request := func(method, path, token, body string, wantStatus int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/admin"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("%s %s: status = %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
		}
		return w.Body.Bytes()
	}
	request(http.MethodGet, "/accounts?accountType=company", "company", "", http.StatusForbidden)
	request(http.MethodGet, "/accounts?accountType=company", "admin", "", http.StatusOK)

	idFrom := func(data []byte) string {
		t.Helper()
		var entity struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &entity); err != nil || entity.ID == "" {
			t.Fatalf("entity id missing: %s (%v)", data, err)
		}
		return entity.ID
	}

	request(http.MethodGet, "/candidates/"+candidate, "", "", 401)
	request(http.MethodGet, "/candidates/"+candidate, "company", "", 403)
	request(http.MethodPatch, "/candidates/"+candidate, "admin", `{"name":"Ada Updated"}`, 200)
	body := request(http.MethodGet, "/candidates/"+candidate, "admin", "", 200)
	if !strings.Contains(string(body), `"name":"Ada Updated"`) {
		t.Fatalf("candidate edit not reflected: %s", body)
	}
	request(http.MethodPatch, "/companies/"+company, "admin", `{"legalName":"Owner Updated"}`, 200)
	body = request(http.MethodGet, "/companies/"+company, "admin", "", 200)
	if !strings.Contains(string(body), `"legalName":"Owner Updated"`) {
		t.Fatalf("company edit not reflected: %s", body)
	}

	const postingBody = `{"title":"Role","seniority_level":"junior","employment_type":"full-time","work_mode":"remote","open_positions":1,"application_opening":"2026-12-01T10:00:00Z","amarat":[{"title":"Go"}]}`
	jobs := "/companies/" + company + "/jobs"
	jobID := idFrom(request(http.MethodPost, jobs, "admin", postingBody, 201))
	request(http.MethodGet, jobs, "admin", "", 200)
	request(http.MethodGet, "/companies/"+foreign+"/jobs/"+jobID, "admin", "", 404)
	request(http.MethodDelete, "/companies/"+foreign+"/jobs/"+jobID, "admin", "", 404)
	request(http.MethodPut, jobs+"/"+jobID, "admin", strings.Replace(postingBody, "Role", "Edited", 1), 200)
	request(http.MethodDelete, jobs+"/"+jobID, "admin", "", 204)
	request(http.MethodGet, jobs+"/"+jobID, "admin", "", 404)
	var retained bool
	if err := pool.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM job_postings WHERE id = $1::uuid", jobID).Scan(&retained); err != nil || !retained {
		t.Fatalf("posting was not retained with a deletion marker (%v)", err)
	}

	modules := "/companies/" + company + "/modules"
	const moduleBody = `{"name":"Questions","type":"behavioral"}`
	moduleID := idFrom(request(http.MethodPost, modules, "admin", moduleBody, 201))
	request(http.MethodGet, modules, "admin", "", 200)
	request(http.MethodPut, modules+"/"+moduleID, "admin", `{"name":"Updated","type":"behavioral"}`, 200)
	request(http.MethodDelete, "/companies/"+foreign+"/modules/"+moduleID, "admin", "", 404)
	_, err = pool.Exec(ctx, `
		INSERT INTO assessment_questions (id, test_module_id, prompt, response_format, scoring_method, max_points, amara_name)
		VALUES (gen_random_uuid(), $1::uuid, 'Explain', 'long_text', 'human', 1, 'Go')`, moduleID)
	if err != nil {
		t.Fatal(err)
	}
	request(http.MethodDelete, modules+"/"+moduleID, "admin", "", 409)
	if _, err := pool.Exec(ctx, "DELETE FROM assessment_questions WHERE test_module_id = $1::uuid", moduleID); err != nil {
		t.Fatal(err)
	}
	request(http.MethodDelete, modules+"/"+moduleID, "admin", "", 204)
	request(http.MethodGet, modules+"/"+moduleID, "admin", "", 404)

	published := idFrom(request(http.MethodPost, modules, "admin", moduleBody, 201))
	if _, err := pool.Exec(ctx, "UPDATE modules SET published = true WHERE id = $1::uuid", published); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPut, modules+"/"+published, "admin", moduleBody, 409)
	request(http.MethodDelete, modules+"/"+published, "admin", "", 409)
}
