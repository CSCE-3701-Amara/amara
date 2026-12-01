package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidCredentialCode = errors.New("invalid or expired credential code")
	ErrCredentialDelivery    = errors.New("credential code delivery failed")
	ErrCurrentPassword       = errors.New("current password is incorrect")
)

type ManagedAccountCreate struct {
	AccountType AccountType `json:"accountType"`
	Name        string      `json:"name"`
	Email       string      `json:"email"`
	CompanyID   string      `json:"companyId"`
}

func (input ManagedAccountCreate) Normalized() ManagedAccountCreate {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	return input
}

func (input ManagedAccountCreate) Validate() error {
	if !IsManagedAccountType(input.AccountType) || input.Name == "" || utf8.RuneCountInString(input.Name) > 200 || !validEmail(input.Email) {
		return fmt.Errorf("%w: account type, name and email are required", ErrInvalidRegistration)
	}
	if (input.AccountType == AccountTypeInterviewer) != (input.CompanyID != "") {
		return fmt.Errorf("%w: companyId is required only for interviewers", ErrInvalidRegistration)
	}
	return nil
}

func ValidateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < 8 || utf8.RuneCountInString(password) > 128 {
		return fmt.Errorf("%w: password must be between 8 and 128 characters", ErrInvalidRegistration)
	}
	return nil
}

func ValidateSystemAdminEmail(email string) error {
	if !validEmail(email) {
		return fmt.Errorf("%w: administrator email is invalid", ErrInvalidRegistration)
	}
	return nil
}
