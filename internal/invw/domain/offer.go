package domain

import (
	"errors"
	"time"
)

var (
	ErrOfferNotFound            = errors.New("offer or application was not found")
	ErrOfferConflict            = errors.New("offer cannot be recorded in its current state")
	ErrOfferExpired             = errors.New("offer deadline has passed")
	ErrOfferCapacityExceeded    = errors.New("offer would exceed the posting's capacity")
	ErrOfferCapacityUnavailable = errors.New("posting capacity is unavailable")
	ErrOfferDeadlineInvalid     = errors.New("response deadline must be in the future")
)

type Offer struct {
	ID                  string     `json:"id"`
	ApplicationID       string     `json:"applicationId"`
	JobTitle            string     `json:"jobTitle"`
	CompensationSummary string     `json:"compensationSummary"`
	ProposedStartDate   string     `json:"proposedStartDate"`
	ResponseDeadline    time.Time  `json:"responseDeadline"`
	Message             *string    `json:"message"`
	Status              string     `json:"status"`
	Response            *string    `json:"response"`
	RespondedAt         *time.Time `json:"respondedAt"`
	WithdrawnAt         *time.Time `json:"withdrawnAt"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           *time.Time `json:"updatedAt"`
}

type OfferViewer struct {
	CandidateID string
	CompanyID   string
}

type OfferQuery struct {
	ApplicationID string
	Status        string
	Limit, Offset int
}

type OfferCreate struct {
	CompensationSummary     string    `json:"compensationSummary"`
	ProposedStartDate       string    `json:"proposedStartDate"`
	ResponseDeadline        time.Time `json:"responseDeadline"`
	Message                 *string   `json:"message"`
	ConfirmCapacityExceeded bool      `json:"confirmCapacityExceeded"`
}
