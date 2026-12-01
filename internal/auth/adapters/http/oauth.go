package http

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

const (
	oauthStateCookie   = "__Host-amara_oauth_state"
	oauthMFACookie     = "__Host-amara_oauth_mfa"
	oauthProfilePath   = "/candidate/profile"
	oauthDashboardPath = "/candidate/dashboard"
)

type OAuthHandler struct {
	login      *application.LoginService
	repository ports.OAuthRepository
	validator  ports.SessionValidator
	providers  []oauthProvider
	client     *http.Client
}

func NewOAuthHandler(login *application.LoginService, repository ports.OAuthRepository, validator ports.SessionValidator) *OAuthHandler {
	return &OAuthHandler{
		login: login, repository: repository, validator: validator, providers: loadOAuthProviders(os.Getenv),
		client: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (h *OAuthHandler) RegisterRoutes(group *gin.RouterGroup) {
	routes := group.Group("/auth/oauth", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
	})
	routes.GET("/providers", h.providerStatus)
	routes.GET("/links", CandidateAuth(h.validator), h.links)
	routes.GET("/:provider/start", h.startLogin)
	routes.POST("/:provider/start", CandidateAuth(h.validator), h.startLink)
	routes.GET("/:provider/callback", h.callback)
	routes.POST("/mfa/verify", h.verifyMFA)
}

func (h *OAuthHandler) providerStatus(c *gin.Context) {
	type availability struct {
		Provider              string   `json:"provider"`
		Available             bool     `json:"available"`
		CredentialsConfigured bool     `json:"credentialsConfigured"`
		RequiredConfiguration []string `json:"requiredConfiguration"`
		CallbackPath          string   `json:"callbackPath"`
		Message               string   `json:"message"`
	}
	providers := make([]availability, 0, len(h.providers))
	for _, provider := range h.providers {
		message := "Connect this provider in your candidate profile before using it to sign in."
		if provider.origin == "" {
			message = "Provider sign-in requires server credentials and a valid callback URL."
		}
		providers = append(providers, availability{
			Provider: provider.name, Available: provider.origin != "", CredentialsConfigured: provider.credentialsConfigured,
			CallbackPath: provider.callbackPath(), Message: message,
			RequiredConfiguration: []string{provider.prefix + "_CLIENT_ID", provider.prefix + "_CLIENT_SECRET", provider.prefix + "_REDIRECT_URL"},
		})
	}
	c.JSON(http.StatusOK, gin.H{"providers": providers})
}

func (h *OAuthHandler) links(c *gin.Context) {
	identity, _ := Identity(c)
	providers, err := h.repository.LinkedOAuthProviders(c.Request.Context(), identity.AccountID)
	if err != nil {
		writeProblem(c.Writer, http.StatusInternalServerError, "oauth_unavailable", "Connected providers could not be loaded.")
		return
	}
	if providers == nil {
		providers = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"providers": providers})
}

func (h *OAuthHandler) startLogin(c *gin.Context) {
	h.start(c, "login", "", "")
}

func (h *OAuthHandler) startLink(c *gin.Context) {
	identity, _ := Identity(c)
	h.start(c, "link", identity.AccountID, oauthSessionHash(oauthCookie(c, sessionCookieName)))
}

func (h *OAuthHandler) start(c *gin.Context, purpose, candidateID, sessionHash string) {
	provider, ok := h.provider(c.Param("provider"))
	if !ok {
		writeProblem(c.Writer, http.StatusServiceUnavailable, "oauth_unavailable", "This sign-in provider is unavailable.")
		return
	}
	if purpose == "link" && oauthOrigin(c) != provider.origin {
		writeProblem(c.Writer, http.StatusForbidden, "oauth_origin_invalid", "Start the connection from your account profile.")
		return
	}

	state := newOAuthToken()
	var verifier, challenge string
	if provider.pkce {
		verifier = newOAuthToken()
		digest := sha256.Sum256([]byte(verifier))
		challenge = base64.RawURLEncoding.EncodeToString(digest[:])
	}
	err := h.repository.SaveOAuthFlow(c.Request.Context(), ports.OAuthFlow{
		Token: state, Provider: provider.name, Purpose: purpose, CodeVerifier: verifier,
		CandidateID: candidateID, SessionHash: sessionHash, ExpiresAt: time.Now().Add(application.OAuthFlowLifetime),
	})
	if err != nil {
		writeProblem(c.Writer, http.StatusServiceUnavailable, "oauth_unavailable", "Provider authorization could not be started.")
		return
	}
	setOAuthCookie(c, oauthStateCookie, state)
	destination := provider.authorizationURL(state, challenge)
	if purpose == "link" {
		c.JSON(http.StatusOK, gin.H{"authorizationUrl": destination})
		return
	}
	c.Redirect(http.StatusSeeOther, destination)
}

func (h *OAuthHandler) callback(c *gin.Context) {
	provider, ok := h.provider(c.Param("provider"))
	state := c.Query("state")
	if !ok || len(state) != 43 || subtle.ConstantTimeCompare([]byte(state), []byte(oauthCookie(c, oauthStateCookie))) != 1 {
		c.Redirect(http.StatusSeeOther, "/login?oauth=expired")
		return
	}
	setOAuthCookie(c, oauthStateCookie, "")
	ctx := c.Request.Context()
	flow, err := h.repository.ConsumeOAuthFlow(ctx, state, provider.name, "callback")
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/login?oauth=expired")
		return
	}
	failure := "/login?oauth=failed"
	if flow.Purpose == "link" {
		failure = oauthProfilePath + "?oauth=failed"
		if subtle.ConstantTimeCompare([]byte(flow.SessionHash), []byte(oauthSessionHash(oauthCookie(c, sessionCookieName)))) != 1 {
			c.Redirect(http.StatusSeeOther, failure)
			return
		}
	}
	if c.Query("error") != "" || c.Query("code") == "" {
		c.Redirect(http.StatusSeeOther, failure)
		return
	}
	subject, err := provider.subject(ctx, h.client, c.Query("code"), flow.CodeVerifier)
	if err != nil {
		c.Redirect(http.StatusSeeOther, failure)
		return
	}
	if flow.Purpose == "link" {
		err := h.repository.LinkOAuthIdentity(ctx, flow.CandidateID, flow.SessionHash, provider.name, subject)
		switch {
		case err == nil:
			c.Redirect(http.StatusSeeOther, oauthProfilePath+"?oauth=linked")
		case errors.Is(err, domain.ErrOAuthLinkInUse):
			c.Redirect(http.StatusSeeOther, oauthProfilePath+"?oauth=in-use")
		default:
			c.Redirect(http.StatusSeeOther, failure)
		}
		return
	}
	candidateID, err := h.repository.FindOAuthCandidate(ctx, provider.name, subject)
	if err != nil {
		if errors.Is(err, domain.ErrOAuthUnlinked) {
			failure = "/login?oauth=unlinked"
		}
		c.Redirect(http.StatusSeeOther, failure)
		return
	}
	session, err := h.login.OAuthSession(ctx, candidateID, "")
	if errors.Is(err, domain.ErrMFARequired) {
		token := newOAuthToken()
		err := h.repository.SaveOAuthFlow(ctx, ports.OAuthFlow{
			Token: token, Provider: provider.name, Purpose: "mfa",
			CandidateID: candidateID, ExpiresAt: time.Now().Add(application.OAuthFlowLifetime),
		})
		if err == nil {
			setOAuthCookie(c, oauthMFACookie, token)
			c.Redirect(http.StatusSeeOther, "/login?oauth=mfa")
			return
		}
		c.Redirect(http.StatusSeeOther, failure)
		return
	}
	if err != nil {
		c.Redirect(http.StatusSeeOther, failure)
		return
	}
	setSessionCookie(c.Writer, session)
	c.Redirect(http.StatusSeeOther, oauthDashboardPath)
}

func (h *OAuthHandler) verifyMFA(c *gin.Context) {
	origin := oauthOrigin(c)
	allowed := false
	for _, provider := range h.providers {
		if provider.origin != "" && provider.origin == origin {
			allowed = true
			break
		}
	}
	if !allowed {
		writeProblem(c.Writer, http.StatusForbidden, "oauth_origin_invalid", "Verify the provider sign-in from its original browser.")
		return
	}
	var input struct {
		Code string `json:"code" binding:"required,len=6,numeric"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&input); err != nil {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_mfa_code", "Enter a six-digit authenticator code.")
		return
	}
	token := oauthCookie(c, oauthMFACookie)
	setOAuthCookie(c, oauthMFACookie, "")
	ctx := c.Request.Context()
	flow, err := h.repository.ConsumeOAuthFlow(ctx, token, "", "mfa")
	if err != nil {
		writeProblem(c.Writer, http.StatusUnauthorized, "oauth_expired", "Provider sign-in expired. Start again with your provider.")
		return
	}
	session, err := h.login.OAuthSession(ctx, flow.CandidateID, input.Code)
	if err != nil {
		if errors.Is(err, domain.ErrLoginRateLimited) {
			c.Header("Retry-After", "60")
			writeProblem(c.Writer, http.StatusTooManyRequests, "login_rate_limited", "Wait a minute before starting provider sign-in again.")
			return
		}
		writeProblem(c.Writer, http.StatusUnauthorized, "oauth_mfa_rejected", "Provider sign-in could not be verified. Start again with your provider.")
		return
	}
	setSessionCookie(c.Writer, session)
	c.Status(http.StatusNoContent)
}

func (h *OAuthHandler) provider(name string) (oauthProvider, bool) {
	for _, provider := range h.providers {
		if provider.name == name && provider.origin != "" {
			return provider, true
		}
	}
	return oauthProvider{}, false
}

func newOAuthToken() string {
	var data [32]byte
	_, _ = rand.Read(data[:])
	return base64.RawURLEncoding.EncodeToString(data[:])
}

func oauthSessionHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func oauthOrigin(c *gin.Context) string {
	if origin := c.GetHeader("Origin"); origin != "" {
		return origin
	}
	// The web proxy strips browser-supplied values for this header and
	// forwards only the Origin it matched against the browser-facing host.
	return c.GetHeader("X-Amara-OAuth-Origin")
}

func oauthCookie(c *gin.Context, name string) string {
	cookie, err := c.Request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func setOAuthCookie(c *gin.Context, name, value string) {
	maxAge := int(application.OAuthFlowLifetime.Seconds())
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}
