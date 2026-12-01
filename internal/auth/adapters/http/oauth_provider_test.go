package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestOAuthProviderConfigurationAndAuthorizationURLs(t *testing.T) {
	values := map[string]string{
		"GOOGLE_SIGNIN_CLIENT_ID":      "google-client",
		"GOOGLE_SIGNIN_CLIENT_SECRET":  "google-secret",
		"GOOGLE_SIGNIN_REDIRECT_URL":   "https://app.example.test/v1/auth/oauth/google/callback",
		"GITHUB_OAUTH_CLIENT_ID":       "github-client",
		"GITHUB_OAUTH_CLIENT_SECRET":   "github-secret",
		"GITHUB_OAUTH_REDIRECT_URL":    "https://app.example.test/v1/auth/oauth/github/callback",
		"LINKEDIN_OAUTH_CLIENT_ID":     "linkedin-client",
		"LINKEDIN_OAUTH_CLIENT_SECRET": "linkedin-secret",
		"LINKEDIN_OAUTH_REDIRECT_URL":  "https://app.example.test/v1/auth/oauth/linkedin/callback",
	}
	providers := loadOAuthProviders(func(key string) string { return values[key] })
	if len(providers) != 3 {
		t.Fatalf("provider count = %d", len(providers))
	}
	for _, provider := range providers {
		t.Run(provider.name, func(t *testing.T) {
			if provider.origin != "https://app.example.test" {
				t.Fatalf("provider origin = %q", provider.origin)
			}
			parsed, err := url.Parse(provider.authorizationURL("state-value", "challenge-value"))
			if err != nil {
				t.Fatal(err)
			}
			query := parsed.Query()
			if query.Get("state") != "state-value" || query.Get("redirect_uri") != values[provider.prefix+"_REDIRECT_URL"] {
				t.Fatalf("authorization query = %v", query)
			}
			if provider.pkce && (query.Get("code_challenge") != "challenge-value" || query.Get("code_challenge_method") != "S256") {
				t.Fatalf("PKCE not included: %v", query)
			}
			if !provider.pkce && query.Has("code_challenge") {
				t.Fatalf("unexpected PKCE parameter: %v", query)
			}
		})
	}
	values["GOOGLE_SIGNIN_REDIRECT_URL"] = "https://untrusted.example.test/callback"
	if got := loadOAuthProviders(func(key string) string { return values[key] })[0].origin; got != "" {
		t.Fatalf("wrong callback path accepted: %q", got)
	}
}

func TestOAuthProviderExchangesCodeForStableSubject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Form.Get("code") != "one-time-code" || r.Form.Get("code_verifier") != "pkce-verifier" {
				t.Errorf("token form omitted callback or PKCE data: %v", r.Form)
			}
			_, _ = w.Write([]byte(`{"access_token":"access-token"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer access-token" {
			t.Errorf("userinfo request missing access token")
		}
		_, _ = w.Write([]byte(`{"sub":"stable-provider-subject"}`))
	}))
	defer server.Close()

	provider := oauthProvider{
		name: "google", pkce: true, tokenURL: server.URL + "/token",
		identityURL: server.URL + "/userinfo", redirectURL: "https://app.example.test/v1/auth/oauth/google/callback",
		clientID: "client", clientSecret: "secret",
	}
	subject, err := provider.subject(context.Background(), server.Client(), "one-time-code", "pkce-verifier")
	if err != nil || subject != "stable-provider-subject" {
		t.Fatalf("provider subject = %q, %v", subject, err)
	}

	provider.name = "github"
	provider.pkce = false
	provider.tokenURL = server.URL + "/token"
	provider.identityURL = server.URL + "/github-user"
	githubServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"access_token":"access-token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":123456}`))
	}))
	defer githubServer.Close()
	provider.tokenURL = githubServer.URL + "/token"
	provider.identityURL = githubServer.URL + "/user"
	subject, err = provider.subject(context.Background(), githubServer.Client(), "one-time-code", "")
	if err != nil || subject != "123456" || strings.Contains(subject, "access-token") {
		t.Fatalf("GitHub stable subject = %q, %v", subject, err)
	}
}

func TestOAuthProviderRejectsUnsafeCallbackConfiguration(t *testing.T) {
	base := map[string]string{
		"GOOGLE_SIGNIN_CLIENT_ID":     "client",
		"GOOGLE_SIGNIN_CLIENT_SECRET": "secret",
		"GOOGLE_SIGNIN_REDIRECT_URL":  "https://app.example.test/v1/auth/oauth/google/callback",
	}
	tests := []struct {
		name       string
		mutate     func(map[string]string)
		wantOrigin string
	}{
		{name: "valid HTTPS callback", wantOrigin: "https://app.example.test"},
		{name: "loopback development callback", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] = "http://localhost:3000/v1/auth/oauth/google/callback"
		}, wantOrigin: "http://localhost:3000"},
		{name: "missing secret", mutate: func(values map[string]string) {
			delete(values, "GOOGLE_SIGNIN_CLIENT_SECRET")
		}},
		{name: "insecure remote HTTP", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] = "http://app.example.test/v1/auth/oauth/google/callback"
		}},
		{name: "wrong callback path", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] = "https://app.example.test/callback"
		}},
		{name: "query string", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] += "?next=/candidate/profile"
		}},
		{name: "fragment", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] += "#callback"
		}},
		{name: "userinfo", mutate: func(values map[string]string) {
			values["GOOGLE_SIGNIN_REDIRECT_URL"] = "https://user@app.example.test/v1/auth/oauth/google/callback"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := make(map[string]string, len(base))
			for key, value := range base {
				values[key] = value
			}
			if test.mutate != nil {
				test.mutate(values)
			}
			provider := loadOAuthProviders(func(key string) string { return values[key] })[0]
			if provider.origin != test.wantOrigin {
				t.Fatalf("callback origin = %q, want %q", provider.origin, test.wantOrigin)
			}
		})
	}
}
