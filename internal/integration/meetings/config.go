package meetings

import (
	"encoding/base64"
	"errors"
	"os"
)

func GoogleFromEnvironment() (*Google, error) {
	clientID := os.Getenv("GOOGLE_OAUTH_CLIENT_ID")
	secret := os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET")
	redirect := os.Getenv("GOOGLE_OAUTH_REDIRECT_URL")
	key := os.Getenv("GOOGLE_TOKEN_ENCRYPTION_KEY")
	if clientID == "" && secret == "" && redirect == "" && key == "" {
		return nil, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(decoded) != 32 {
		return nil, errors.New("GOOGLE_TOKEN_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
	}
	return NewGoogle(GoogleConfig{ClientID: clientID, ClientSecret: secret, RedirectURL: redirect, TokenKey: decoded})
}
