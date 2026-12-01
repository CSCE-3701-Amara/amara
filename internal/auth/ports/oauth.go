package ports

import (
	"context"
	"time"
)

type OAuthFlow struct {
	Token        string
	Provider     string
	Purpose      string
	CodeVerifier string
	CandidateID  string
	SessionHash  string
	ExpiresAt    time.Time
}

type OAuthRepository interface {
	SaveOAuthFlow(context.Context, OAuthFlow) error
	ConsumeOAuthFlow(context.Context, string, string, string) (OAuthFlow, error)
	LinkedOAuthProviders(context.Context, string) ([]string, error)
	LinkOAuthIdentity(context.Context, string, string, string, string) error
	FindOAuthCandidate(context.Context, string, string) (string, error)
}
