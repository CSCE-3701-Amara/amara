package http

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

type oauthCallbackRepository struct {
	flow         ports.OAuthFlow
	consumeCalls int
	linked       []string
}

func (r *oauthCallbackRepository) SaveOAuthFlow(context.Context, ports.OAuthFlow) error { return nil }
func (r *oauthCallbackRepository) ConsumeOAuthFlow(_ context.Context, token, provider, purpose string) (ports.OAuthFlow, error) {
	r.consumeCalls++
	if token != r.flow.Token || provider != r.flow.Provider || purpose != "callback" {
		return ports.OAuthFlow{}, fmt.Errorf("unexpected flow consume request")
	}
	return r.flow, nil
}
func (*oauthCallbackRepository) LinkedOAuthProviders(context.Context, string) ([]string, error) {
	return nil, nil
}
func (r *oauthCallbackRepository) LinkOAuthIdentity(_ context.Context, candidate, session, provider, subject string) error {
	r.linked = []string{candidate, session, provider, subject}
	return nil
}
func (*oauthCallbackRepository) FindOAuthCandidate(context.Context, string, string) (string, error) {
	return "", fmt.Errorf("unexpected candidate lookup")
}

func TestOAuthCallbackLinksProviderIdentityAfterStateAndSessionValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var providerRequests int
	providerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerRequests++
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"access_token":"provider-access-token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"sub":"candidate-provider-subject"}`))
	}))
	defer providerServer.Close()
	state := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	session := "candidate-session"
	repo := &oauthCallbackRepository{flow: ports.OAuthFlow{
		Token: state, Provider: "google", Purpose: "link", CandidateID: "candidate-id",
		SessionHash: oauthSessionHash(session), CodeVerifier: "verifier",
	}}
	provider := oauthProvider{name: "google", origin: "https://app.example.test", tokenURL: providerServer.URL + "/token", identityURL: providerServer.URL + "/userinfo"}
	handler := &OAuthHandler{repository: repo, providers: []oauthProvider{provider}, client: providerServer.Client()}
	request := httptest.NewRequest(http.MethodGet, "/v1/auth/oauth/google/callback?state="+url.QueryEscape(state)+"&code=one-time-code", nil)
	request.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: state})
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = request
	ctx.Params = gin.Params{{Key: "provider", Value: "google"}}

	handler.callback(ctx)

	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != oauthProfilePath+"?oauth=linked" {
		t.Fatalf("callback response = %d %q", recorder.Code, recorder.Header().Get("Location"))
	}
	if repo.consumeCalls != 1 || len(repo.linked) != 4 || repo.linked[0] != "candidate-id" ||
		repo.linked[1] != oauthSessionHash(session) || repo.linked[2] != "google" || repo.linked[3] != "candidate-provider-subject" {
		t.Fatalf("OAuth identity link = %#v, consume calls = %d", repo.linked, repo.consumeCalls)
	}
	if providerRequests != 2 {
		t.Fatalf("provider requests = %d, want token exchange and userinfo", providerRequests)
	}
}

func TestOAuthCallbackRejectsMismatchedBrowserSessionBeforeProviderExchange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var providerRequests int
	providerServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { providerRequests++ }))
	defer providerServer.Close()
	state := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	repo := &oauthCallbackRepository{flow: ports.OAuthFlow{
		Token: state, Provider: "google", Purpose: "link", CandidateID: "candidate-id",
		SessionHash: oauthSessionHash("original-session"),
	}}
	provider := oauthProvider{name: "google", origin: "https://app.example.test", tokenURL: providerServer.URL + "/token", identityURL: providerServer.URL + "/userinfo"}
	handler := &OAuthHandler{repository: repo, providers: []oauthProvider{provider}, client: providerServer.Client()}
	request := httptest.NewRequest(http.MethodGet, "/v1/auth/oauth/google/callback?state="+url.QueryEscape(state)+"&code=one-time-code", nil)
	request.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: state})
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "different-session"})
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = request
	ctx.Params = gin.Params{{Key: "provider", Value: "google"}}

	handler.callback(ctx)

	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != oauthProfilePath+"?oauth=failed" {
		t.Fatalf("callback response = %d %q", recorder.Code, recorder.Header().Get("Location"))
	}
	if repo.consumeCalls != 1 || len(repo.linked) != 0 || providerRequests != 0 {
		t.Fatalf("mismatched browser session continued: consumes=%d links=%v provider requests=%d", repo.consumeCalls, repo.linked, providerRequests)
	}
}
