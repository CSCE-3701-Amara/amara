package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type oauthProvider struct {
	name, prefix           string
	authorizeURL, tokenURL string
	identityURL, scope     string
	pkce                   bool
	clientID, clientSecret string
	redirectURL, origin    string
	credentialsConfigured  bool
}

func loadOAuthProviders(lookup func(string) string) []oauthProvider {
	providers := []oauthProvider{
		// #nosec G101 -- Public OAuth endpoints; credentials are loaded from configuration below.
		{name: "google", prefix: "GOOGLE_SIGNIN", authorizeURL: "https://accounts.google.com/o/oauth2/v2/auth",
			tokenURL: "https://oauth2.googleapis.com/token", identityURL: "https://openidconnect.googleapis.com/v1/userinfo", scope: "openid", pkce: true},
		// #nosec G101 -- Public OAuth endpoints; credentials are loaded from configuration below.
		{name: "github", prefix: "GITHUB_OAUTH", authorizeURL: "https://github.com/login/oauth/authorize",
			tokenURL: "https://github.com/login/oauth/access_token", identityURL: "https://api.github.com/user", pkce: true},
		// #nosec G101 -- Public OAuth endpoints; credentials are loaded from configuration below.
		{name: "linkedin", prefix: "LINKEDIN_OAUTH", authorizeURL: "https://www.linkedin.com/oauth/v2/authorization",
			tokenURL: "https://www.linkedin.com/oauth/v2/accessToken", identityURL: "https://api.linkedin.com/v2/userinfo", scope: "openid profile"},
	}
	for index := range providers {
		p := &providers[index]
		p.clientID = strings.TrimSpace(lookup(p.prefix + "_CLIENT_ID"))
		p.clientSecret = strings.TrimSpace(lookup(p.prefix + "_CLIENT_SECRET"))
		p.redirectURL = strings.TrimSpace(lookup(p.prefix + "_REDIRECT_URL"))
		p.credentialsConfigured = p.clientID != "" && p.clientSecret != "" && p.redirectURL != ""
		if !p.credentialsConfigured {
			continue
		}
		redirect, err := url.Parse(p.redirectURL)
		if err != nil || redirect.User != nil || redirect.Hostname() == "" || redirect.RawPath != "" ||
			redirect.RawQuery != "" || redirect.ForceQuery || redirect.Fragment != "" || redirect.Path != p.callbackPath() {
			continue
		}
		local := redirect.Hostname() == "localhost" || redirect.Hostname() == "127.0.0.1" || redirect.Hostname() == "::1"
		if redirect.Scheme == "https" || (redirect.Scheme == "http" && local) {
			p.origin = redirect.Scheme + "://" + redirect.Host
		}
	}
	return providers
}

func (p oauthProvider) callbackPath() string {
	return "/v1/auth/oauth/" + p.name + "/callback"
}

func (p oauthProvider) authorizationURL(state, challenge string) string {
	query := url.Values{
		"client_id": {p.clientID}, "redirect_uri": {p.redirectURL}, "state": {state}, "response_type": {"code"},
	}
	if p.scope != "" {
		query.Set("scope", p.scope)
	}
	if p.pkce {
		query.Set("code_challenge", challenge)
		query.Set("code_challenge_method", "S256")
	}
	if p.name == "google" || p.name == "github" {
		query.Set("prompt", "select_account")
	}
	if p.name == "github" {
		query.Set("allow_signup", "false")
	}
	return p.authorizeURL + "?" + query.Encode()
}

func (p oauthProvider) subject(ctx context.Context, client *http.Client, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.redirectURL},
		"client_id": {p.clientID}, "client_secret": {p.clientSecret},
	}
	if p.pkce {
		form.Set("code_verifier", verifier)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := readOAuthResponse(client, request, &token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", errors.New("OAuth token response did not include an access token")
	}

	request, err = http.NewRequestWithContext(ctx, http.MethodGet, p.identityURL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var identity struct {
		Subject string `json:"sub"`
		ID      uint64 `json:"id"`
	}
	if err := readOAuthResponse(client, request, &identity); err != nil {
		return "", err
	}
	if p.name == "github" && identity.ID != 0 {
		return strconv.FormatUint(identity.ID, 10), nil
	}
	if p.name != "github" && strings.TrimSpace(identity.Subject) != "" && len(identity.Subject) <= 255 {
		return identity.Subject, nil
	}
	return "", errors.New("OAuth identity response did not include a stable subject")
}

func readOAuthResponse(client *http.Client, request *http.Request, output any) error {
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("OAuth provider returned HTTP %d", response.StatusCode)
	}
	const maxResponseBytes = 64 << 10
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(content) > maxResponseBytes {
		return errors.New("could not read OAuth provider response")
	}
	// Provider response bodies can contain credentials or personal details.
	if json.Unmarshal(content, output) != nil {
		return errors.New("invalid OAuth provider response")
	}
	return nil
}
