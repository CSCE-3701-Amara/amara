package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	authdatabase "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

func TestCandidateProfileSharingRoutesPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO candidates (
		id, name, email, password_hash, salt, created_at, account_status, biography,
		years_of_experience, github_profile, phone_number, address, birth_date
	) VALUES (
		gen_random_uuid(), 'Mona', 'private@example.test', '', '', now(), 'active', 'Builds web apps',
		0, 'https://github.com/mona', '12345678', 'Private street', '1990-01-01'
	) RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authdatabase.NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	sessionToken := "profile-sharing-" + id
	if err := sessions.CreateSession(ctx, ports.Session{
		AccountID: id, AccountType: domain.AccountTypeCandidate,
		Token: sessionToken, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	repo, err := authdatabase.NewProfileRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	service, err := application.NewProfileService(repo)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := authhttp.NewProfileHandler(service, sessions)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler.RegisterRoutes(router.Group("/v1"))

	request := func(method, path, session string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "amara_session", Value: session})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("%s returned %d, want %d: %s", method, rec.Code, wantStatus, rec.Body)
		}
		return rec
	}
	const sharePath = "/v1/candidates/me/share"
	const readPath = "/v1/candidates/shared/"
	request(http.MethodPost, sharePath, "", http.StatusUnauthorized)
	request(http.MethodGet, readPath+id, "", http.StatusNotFound)
	request(http.MethodGet, readPath+"invalid-token", "", http.StatusNotFound)

	createShare := func() string {
		t.Helper()
		rec := request(http.MethodPost, sharePath, sessionToken, http.StatusOK)
		var share struct{ Token string }
		if err := json.Unmarshal(rec.Body.Bytes(), &share); err != nil || share.Token == "" || share.Token == id {
			t.Fatalf("expected an independent share token, got %q (%v)", share.Token, err)
		}
		return share.Token
	}
	token := createShare()
	if retry := createShare(); retry != token {
		t.Fatal("repeated sharing changed the token")
	}

	request(http.MethodDelete, sharePath, "", http.StatusUnauthorized)
	public := request(http.MethodGet, readPath+token, "", http.StatusOK)
	if public.Header().Get("Cache-Control") != "no-store" || public.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("unexpected share headers: %v", public.Header())
	}
	wantProfile := map[string]any{
		"name": "Mona", "biography": "Builds web apps", "yearsOfExperience": float64(0),
		"githubProfile": "https://github.com/mona",
	}
	var profile map[string]any
	if err := json.Unmarshal(public.Body.Bytes(), &profile); err != nil || !reflect.DeepEqual(profile, wantProfile) {
		t.Fatalf("unexpected public profile: %s (%v)", public.Body, err)
	}

	request(http.MethodDelete, sharePath, sessionToken, http.StatusNoContent)
	request(http.MethodDelete, sharePath, sessionToken, http.StatusNoContent)
	request(http.MethodGet, readPath+token, "", http.StatusNotFound)
	newToken := createShare()
	if newToken == token {
		t.Fatal("creating a new share reused the revoked token")
	}
	request(http.MethodGet, readPath+token, "", http.StatusNotFound)
	request(http.MethodGet, readPath+newToken, "", http.StatusOK)

	if _, err := pool.Exec(ctx, "UPDATE candidates SET deactivated_at = now() WHERE id = $1::uuid", id); err != nil {
		t.Fatal(err)
	}
	inactive := request(http.MethodPost, sharePath, sessionToken, http.StatusUnauthorized)
	var response struct {
		Error struct{ Code string }
	}
	if err := json.Unmarshal(inactive.Body.Bytes(), &response); err != nil || response.Error.Code != "authentication_required" {
		t.Fatalf("unexpected inactive profile response: %s (%v)", inactive.Body, err)
	}
	request(http.MethodDelete, sharePath, sessionToken, http.StatusUnauthorized)
	request(http.MethodGet, readPath+newToken, "", http.StatusNotFound)
}
