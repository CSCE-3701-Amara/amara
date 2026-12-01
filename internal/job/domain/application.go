package domain

import (
	"errors"
	"fmt"
	"time"
)

const (
	ApplicationAdmitted    = "admitted"
	ApplicationScreenedOut = "screened_out"
)

var (
	ErrApplicationPostingUnavailable = errors.New("posting is not accepting applications")
	ErrApplicationNotOpenYet         = fmt.Errorf("%w: applications have not opened yet", ErrApplicationPostingUnavailable)
	ErrApplicationDeadlinePassed     = fmt.Errorf("%w: the application deadline has passed", ErrApplicationPostingUnavailable)
	ErrApplicationPostingArchived    = fmt.Errorf("%w: the posting is archived", ErrApplicationPostingUnavailable)
	ErrApplicationLimitReached       = errors.New("posting application limit reached")
	ErrDuplicateApplication          = errors.New("candidate has already applied to this posting")
	ErrCandidateUnavailable          = errors.New("candidate is not eligible to apply")
)

// Application is JOB's submission and initial experience screening result. Later pipeline state is owned by INVW.
type Application struct {
	ID                      string    `json:"id"`
	ReferenceNumber         int32     `json:"reference_number"`
	PostingID               string    `json:"posting_id"`
	Status                  string    `json:"status"`
	SubmittedAt             time.Time `json:"submitted_at"`
	ScreenedOut             bool      `json:"screened_out"`
	ScreeningCompletedAt    time.Time `json:"screening_completed_at"`
	FailedAmarat            []string  `json:"failed_amarat"`
	FailedScreeningCriteria []string  `json:"failed_screening_criteria"`
}

// FailedExperienceCriteria reports unmet experience requirements at submission.
func FailedExperienceCriteria(minimum, years *int32) []string {
	if minimum == nil || *minimum == 0 || (years != nil && *years >= *minimum) {
		return []string{}
	}
	if years == nil {
		return []string{fmt.Sprintf("Enter your years of experience in your profile. This role requires at least %d.", *minimum)}
	}
	return []string{fmt.Sprintf("This role requires at least %d years of experience.", *minimum)}
}

// ApplicationCapReached reports whether accepted submissions filled the configured cap.
func ApplicationCapReached(maxApplications *int32, accepted int64) bool {
	return maxApplications != nil && accepted >= int64(*maxApplications)
}

// ApplicationIsOpen checks whether a published, non-archived posting accepts applications now.
func ApplicationIsOpen(status string, opening, deadline *time.Time, now time.Time) bool {
	return status == PostingPublished &&
		(opening == nil || !now.Before(*opening)) &&
		(deadline == nil || now.Before(*deadline))
}
