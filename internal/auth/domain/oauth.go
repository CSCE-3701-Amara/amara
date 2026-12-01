package domain

import "errors"

var (
	ErrOAuthFlowInvalid = errors.New("provider sign-in expired or was already used")
	ErrOAuthUnlinked    = errors.New("provider identity is not connected to an account")
	ErrOAuthLinkInUse   = errors.New("an account already uses this provider identity, or this account already has a different identity for this provider")
)
