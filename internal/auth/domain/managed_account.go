package domain

import (
	"errors"
	"time"
)

var ErrManagedAccountNotFound = errors.New("managed account not found")

type ManagedAccount struct {
	ID                  string      `json:"id"`
	AccountType         AccountType `json:"accountType"`
	Name                string      `json:"name"`
	Email               string      `json:"email"`
	AccountStatus       *string     `json:"accountStatus"`
	CompanyID           *string     `json:"companyId"`
	Approved            *bool       `json:"approved"`
	Banned              *bool       `json:"banned"`
	CompanyBanAvailable bool        `json:"companyBanAvailable,omitempty"`
	BanReason           *string     `json:"banReason"`
	DeactivatedAt       *time.Time  `json:"deactivatedAt"`
	DeletedAt           *time.Time  `json:"deletedAt"`
}

func IsManagedAccountType(accountType AccountType) bool {
	switch accountType {
	case AccountTypeCandidate, AccountTypeInterviewer, AccountTypeCompany:
		return true
	default:
		return false
	}
}

var (
	ErrManagedAccountTransition = errors.New("invalid managed account transition")
	ErrCompanyBanUnavailable    = errors.New("company ban posting effects unavailable")
)

type ManagedAccountAction string

const (
	ManagedAccountBan        ManagedAccountAction = "ban"
	ManagedAccountUnban      ManagedAccountAction = "unban"
	ManagedAccountDeactivate ManagedAccountAction = "deactivate"
	ManagedAccountReactivate ManagedAccountAction = "reactivate"
	ManagedAccountDelete     ManagedAccountAction = "delete"
	ManagedAccountResetLogin ManagedAccountAction = "reset_credentials"
)

func (action ManagedAccountAction) Valid() bool {
	switch action {
	case ManagedAccountBan, ManagedAccountUnban, ManagedAccountDeactivate, ManagedAccountReactivate, ManagedAccountDelete, ManagedAccountResetLogin:
		return true
	default:
		return false
	}
}
