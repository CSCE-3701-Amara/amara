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
	canddb "github.com/CSCE-3701-Amara/amara/internal/cand/adapters/database"
	candports "github.com/CSCE-3701-Amara/amara/internal/cand/ports"
	jobdb "github.com/CSCE-3701-Amara/amara/internal/job/adapters/database"
	jobhttp "github.com/CSCE-3701-Amara/amara/internal/job/adapters/http"
	jobapp "github.com/CSCE-3701-Amara/amara/internal/job/application"
	jobdomain "github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestJobPostingTaxonomyAdministrationPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Postgres(t)
	const (
		adminID   = "00000000-0000-4000-8000-000000000001"
		companyID = "00000000-0000-4000-8000-000000000002"
	)
	_, err := pool.Exec(ctx, `
		INSERT INTO auth_system_administrators (id, email, password_hash, salt)
		VALUES ('00000000-0000-4000-8000-000000000001', 'admin@example.test', '', '');
		INSERT INTO companies (id, legal_name, email, password_hash, salt, approved)
		VALUES ('00000000-0000-4000-8000-000000000002', 'Employer', 'employer@example.test', '', '', true);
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
		{Token: "company", AccountID: companyID, AccountType: authdomain.AccountTypeCompany, ExpiresAt: time.Now().Add(time.Hour)},
	} {
		if err := authRepo.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}

	router := gin.New()
	v1 := router.Group("/v1")
	jobhttp.NewTaxonomyHandler(jobapp.NewTaxonomies(jobdb.NewTaxonomyRepository(pool)), authhttp.SystemAdminAuth(authRepo)).RegisterRoutes(v1)
	jobhttp.NewPostingHandler(jobapp.NewPostingManagement(jobdb.NewPostingManagementRepository(pool)), authhttp.AuthenticatedAuth(authRepo)).RegisterRoutes(v1)
	request := func(method, path, token, body string, wantStatus int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
		}
		return w.Body.Bytes()
	}

	const grades = "/admin/taxonomies/job-grades"
	const types = "/admin/taxonomies/job-types"
	const publicGrades = "/job-posting-taxonomies/job-grades"
	const gradeBody = `{"code":" Interim ","label":"Interim"}`
	const typeBody = `{"code":"contract","label":"Contract"}`
	request(http.MethodPost, grades, "", gradeBody, 401)
	request(http.MethodPost, grades, "company", gradeBody, 403)
	request(http.MethodPost, grades, "admin", `{"code":"interim","label":" "}`, 422)
	request(http.MethodPost, grades, "admin", `{"code":"jr","label":"Junior"}{}`, 400)
	var grade jobdomain.TaxonomyValue
	if err := json.Unmarshal(request(http.MethodPost, grades, "admin", gradeBody, 201), &grade); err != nil || grade.ID == "" || grade.Code != "interim" {
		t.Fatalf("unexpected grade %+v (%v)", grade, err)
	}
	request(http.MethodPost, grades, "admin", `{"code":"INTERIM","label":"Duplicate"}`, 409)
	request(http.MethodPost, types, "admin", typeBody, 201)
	request(http.MethodPatch, types+"/"+grade.ID, "admin", `{"label":"Wrong taxonomy"}`, 404)
	request(http.MethodPatch, grades+"/"+grade.ID, "admin", `{"label":"Interim grade"}`, 200)
	if body := request(http.MethodGet, publicGrades, "", "", 200); !strings.Contains(string(body), `"label":"Interim grade"`) {
		t.Fatalf("renamed public label missing: %s", body)
	}

	const postingBody = `{"title":"Role","seniority_level":"INTERIM","employment_type":"full-time","work_mode":"hybrid","open_positions":1,"application_opening":"2026-12-01T10:00:00Z","amarat":[{"title":"Go"}]}`
	var posting jobdomain.Posting
	if err := json.Unmarshal(request(http.MethodPost, "/jobs", "company", postingBody, 201), &posting); err != nil || posting.ID == "" || posting.SeniorityLevel != "interim" || posting.EmploymentType != "full-time" {
		t.Fatalf("unexpected posting %+v (%v)", posting, err)
	}

	request(http.MethodDelete, grades+"/"+grade.ID, "admin", "", 204)
	request(http.MethodDelete, grades+"/"+grade.ID, "admin", "", 204)
	if body := request(http.MethodGet, publicGrades, "", "", 200); strings.Contains(string(body), `"code":"interim"`) {
		t.Fatalf("retired grade exposed as active: %s", body)
	}
	if body := request(http.MethodGet, grades, "admin", "", 200); !strings.Contains(string(body), `"retiredAt":`) {
		t.Fatalf("retired grade missing from administration list: %s", body)
	}
	request(http.MethodPost, grades, "admin", gradeBody, 409)
	request(http.MethodPost, "/jobs", "company", postingBody, 400)
	if _, err := pool.Exec(ctx, "UPDATE job_postings SET seniority_level = ' Interim ' WHERE id = $1::uuid", posting.ID); err != nil {
		t.Fatal(err)
	}
	jobPath := "/jobs/" + posting.ID
	if body := request(http.MethodPut, jobPath, "company", strings.Replace(postingBody, "Role", "Edited", 1), 200); !strings.Contains(string(body), `"seniority_level":" Interim "`) {
		t.Fatalf("previously stored value was changed: %s", body)
	}
	request(http.MethodPost, jobPath+"/publish", "company", "", 200)
	feed, err := canddb.NewJobFeedRepository(pool).ListPublished(ctx, candports.JobFeedQuery{SeniorityLevel: "interim", EmploymentType: "FULL-TIME", Limit: 10})
	if err != nil || len(feed.Postings) != 1 || feed.Postings[0].ID != posting.ID {
		t.Fatalf("filtering with retired grade = %+v (%v)", feed, err)
	}
}
