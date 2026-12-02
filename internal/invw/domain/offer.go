package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type ExistingOfferError struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (e *ExistingOfferError) Error() string {
	return fmt.Sprintf("an offer already exists for this application (offer %s, status %s)", e.ID, e.Status)
}

func (e *ExistingOfferError) Unwrap() error { return ErrOfferConflict }

type OfferCapacityUnavailableError struct{ PostingID string }

func (e *OfferCapacityUnavailableError) Error() string {
	return "Set the number of open positions on the job posting before sending an offer."
}
func (e *OfferCapacityUnavailableError) Unwrap() error { return ErrOfferCapacityUnavailable }

var (
	ErrOfferNotFound            = errors.New("offer or application was not found")
	ErrOfferConflict            = errors.New("offer cannot be recorded in its current state")
	ErrOfferExpired             = errors.New("offer deadline has passed")
	ErrOfferCapacityExceeded    = errors.New("offer would exceed the posting's capacity")
	ErrOfferCapacityUnavailable = errors.New("posting capacity is unavailable")
	ErrOfferDeadlineInvalid     = errors.New("response deadline must be in the future")
)

type Offer struct {
	ID                  string          `json:"id"`
	ApplicationID       string          `json:"applicationId"`
	JobTitle            string          `json:"jobTitle"`
	CompensationSummary string          `json:"compensationSummary"`
	ProposedStartDate   string          `json:"proposedStartDate"`
	ResponseDeadline    time.Time       `json:"responseDeadline"`
	Message             *string         `json:"message"`
	Status              string          `json:"status"`
	Response            *string         `json:"response"`
	RespondedAt         *time.Time      `json:"respondedAt"`
	WithdrawnAt         *time.Time      `json:"withdrawnAt"`
	CreatedAt           time.Time       `json:"createdAt"`
	UpdatedAt           *time.Time      `json:"updatedAt"`
	DeadlineHistory     json.RawMessage `json:"deadlineHistory"`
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

type OfferDeadlineExtension struct {
	ResponseDeadline time.Time `json:"responseDeadline"`
	Reason           string    `json:"reason"`
}
