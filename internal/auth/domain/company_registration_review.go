package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	CompanyRegistrationApproved = "approved"
	CompanyRegistrationRejected = "rejected"

	ApproveCompanyRegistration = "approve"
	RejectCompanyRegistration  = "reject"
	RequestCompanyInformation  = "request_more_info"
)

var (
	ErrCompanyRegistrationNotFound         = errors.New("company registration request not found")
	ErrCompanyRegistrationReviewed         = errors.New("company registration request already reviewed")
	ErrInvalidCompanyRegistrationRequestID = errors.New("invalid company registration request ID")
	ErrInvalidCompanyReview                = errors.New("invalid company registration review")
)

type CompanyRegistrationReview struct {
	ID                        string     `json:"id"`
	CompanyName               string     `json:"companyName"`
	RegistrationNumber        string     `json:"registrationNumber"`
	RequesterName             *string    `json:"requesterName,omitempty"`
	Email                     string     `json:"email"`
	Status                    string     `json:"status"`
	CreatedAt                 time.Time  `json:"createdAt"`
	ReviewedAt                *time.Time `json:"reviewedAt"`
	ReviewReason              *string    `json:"reviewReason"`
	VerificationSource        *string    `json:"verificationSource,omitempty"`
	VerificationReference     *string    `json:"verificationReference,omitempty"`
	RequesterIdentityVerified bool       `json:"requesterIdentityVerified"`
	RequesterIdentityMethod   *string    `json:"requesterIdentityMethod,omitempty"`
}

type CompanyRegistrationDecision struct {
	Decision                  string `json:"decision"`
	Reason                    string `json:"reason"`
	VerificationSource        string `json:"verificationSource,omitempty"`
	VerificationReference     string `json:"verificationReference,omitempty"`
	RequesterIdentityVerified bool   `json:"requesterIdentityVerified,omitempty"`
	RequesterIdentityMethod   string `json:"requesterIdentityMethod,omitempty"`
}

func (d CompanyRegistrationDecision) Normalized() CompanyRegistrationDecision {
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Decision == ApproveCompanyRegistration && d.Reason == "" {
		d.Reason = "Requester identity verified."
	}
	d.VerificationSource = strings.TrimSpace(d.VerificationSource)
	d.VerificationReference = strings.TrimSpace(d.VerificationReference)
	d.RequesterIdentityMethod = strings.TrimSpace(d.RequesterIdentityMethod)
	return d
}

func (d CompanyRegistrationDecision) Validate() error {
	switch d.Decision {
	case ApproveCompanyRegistration, RejectCompanyRegistration, RequestCompanyInformation:
	default:
		return ErrInvalidCompanyReview
	}
	if (d.Decision != ApproveCompanyRegistration && strings.TrimSpace(d.Reason) == "") || utf8.RuneCountInString(d.Reason) > 2000 || strings.ContainsRune(d.Reason, 0) {
		return ErrInvalidCompanyReview
	}
	if d.Decision == ApproveCompanyRegistration &&
		(!optionalReviewEvidenceText(d.VerificationSource, 300) || !optionalReviewEvidenceText(d.VerificationReference, 1000) ||
			!d.RequesterIdentityVerified || !optionalReviewEvidenceText(d.RequesterIdentityMethod, 300)) {
		return ErrInvalidCompanyReview
	}
	return nil
}

func optionalReviewEvidenceText(value string, max int) bool {
	return utf8.RuneCountInString(value) <= max && !strings.ContainsRune(value, 0)
}

type CompanyRegistrationPage struct {
	Data       []CompanyRegistrationReview   `json:"data"`
	Pagination CompanyRegistrationPagination `json:"pagination"`
}

type CompanyRegistrationPagination struct {
	Limit  int32 `json:"limit"`
	Offset int64 `json:"offset"`
	Total  int64 `json:"total"`
}
