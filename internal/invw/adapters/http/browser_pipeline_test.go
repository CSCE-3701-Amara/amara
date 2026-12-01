package http

import (
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	authdb "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authapp "github.com/CSCE-3701-Amara/amara/internal/auth/application"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

// This opt-in test runs the real handlers and session store in an isolated schema,
// with Next.js and Chromium talking to them over HTTP.
func TestBrowserPipelineAssessmentPostgres(t *testing.T) {
	if os.Getenv("AMARA_BROWSER_E2E") != "1" {
		t.Skip("set AMARA_BROWSER_E2E=1 to run the browser integration test")
	}
	pool := testutil.Postgres(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	_, err := pool.Exec(ctx, `
INSERT INTO companies(id,email,password_hash,salt,legal_name,approved) VALUES
('00000000-0000-0000-0000-000000000002','browser-company@example.test','','','Company',true);
INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status) VALUES
('00000000-0000-0000-0000-000000000021','00000000-0000-0000-0000-000000000002','Browser grader','browser-grader@example.test','','',now(),'active');
INSERT INTO candidates(id,name,email,password_hash,salt,created_at,account_status) VALUES
('00000000-0000-0000-0000-000000000001','First','browser-first@example.test','','',now(),'active'),
('00000000-0000-0000-0000-000000000009','Second','browser-second@example.test','','',now(),'active');
INSERT INTO job_postings(id,company_id,title) VALUES
('00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000002','Browser role');
INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES
('00000000-0000-0000-0000-000000000004','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000001','admitted',false);
INSERT INTO modules(id,company_id,name,type,published,authoring_definition) VALUES
('00000000-0000-0000-0000-000000000020','00000000-0000-0000-0000-000000000002','Browser assessment','behavioral',true,
 '{"name":"Browser assessment","type":"behavioral","questions":[{"prompt":"Describe your approach","format":"long_text"}]}');
`)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authdb.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []authports.Session{
		{Token: "browser-company", AccountID: "00000000-0000-0000-0000-000000000002", AccountType: authdomain.AccountTypeCompany, ExpiresAt: time.Now().Add(time.Hour)},
		{Token: "browser-candidate", AccountID: "00000000-0000-0000-0000-000000000001", AccountType: authdomain.AccountTypeCandidate, ExpiresAt: time.Now().Add(time.Hour)},
	} {
		if err := sessions.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	v1 := router.Group("/v1")
	profiles, err := authdb.NewProfileRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	profileService, err := authapp.NewProfileService(profiles)
	if err != nil {
		t.Fatal(err)
	}
	profileHandler, err := authhttp.NewProfileHandler(profileService, sessions)
	if err != nil {
		t.Fatal(err)
	}
	profileHandler.RegisterRoutes(v1)
	NewPipelineHandler(database.NewPipelineRepository(pool), sessions).RegisterRoutes(v1)
	NewModuleHandler(database.NewModuleRepository(pool), sessions).RegisterRoutes(v1)
	NewAssessmentHandler(database.NewAssessmentRepository(pool), sessions).RegisterRoutes(v1)
	server := httptest.NewServer(router)
	defer server.Close()
	workerErrors := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := database.SpawnAssessmentInstances(ctx, pool); err != nil {
					select {
					case workerErrors <- err:
					default:
					}
					return
				}
			}
		}
	}()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	_, file, _, _ := runtime.Caller(0)
	webDir := filepath.Join(filepath.Dir(file), "../../../../web")
	cmd := exec.CommandContext(ctx, "npx", "playwright", "test", "tests/browser/pipeline-real.spec.ts", "--workers=1", "--output", filepath.Join(t.TempDir(), "playwright"))
	cmd.Dir = webDir
	cmd.Env = append(os.Environ(), "AMARA_REAL_PIPELINE=1", "API_URL="+server.URL, fmt.Sprintf("PLAYWRIGHT_PORT=%d", port))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("browser workflow: %v", err)
	}
	select {
	case err := <-workerErrors:
		t.Fatalf("assessment worker: %v", err)
	default:
	}
	var oldVersion, newVersion, status, response string
	err = pool.QueryRow(ctx, `SELECT pe.pipeline_version_id::text,p.published_version_id::text,a.status,
		a.saved_responses::text FROM pipeline_executions pe
		JOIN applications ap ON ap.id=pe.application_id JOIN pipelines p ON p.posting_id=ap.posting_id
		JOIN assessment_attempts a ON a.candidate_id=ap.cand_id
        JOIN stage_executions se ON se.id=a.stage_execution_id
        JOIN pipeline_stages s ON s.id=se.stage_id AND s.name='First assessment'
		WHERE ap.id='00000000-0000-0000-0000-000000000004' LIMIT 1`).Scan(&oldVersion, &newVersion, &status, &response)
	if err != nil {
		t.Fatal(err)
	}
	if oldVersion == newVersion || status != "submitted" || !strings.Contains(response, "A careful approach") {
		t.Fatalf("old=%s new=%s status=%s responses=%s", oldVersion, newVersion, status, response)
	}
	_, err = pool.Exec(ctx, `INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES
('00000000-0000-0000-0000-000000000008','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000009','admitted',false)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SpawnAssessmentInstances(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var admittedVersion string
	if err := pool.QueryRow(ctx, `SELECT pipeline_version_id::text FROM pipeline_executions WHERE application_id='00000000-0000-0000-0000-000000000008'`).Scan(&admittedVersion); err != nil {
		t.Fatal(err)
	}
	if admittedVersion != newVersion {
		t.Fatalf("new application uses %s, want %s", admittedVersion, newVersion)
	}
}
