package domain

import (
	"errors"
	"time"
)

type TaxonomyKind string

const (
	JobGrades TaxonomyKind = "job-grades"
	JobTypes  TaxonomyKind = "job-types"
)

func (k TaxonomyKind) Valid() bool {
	return k == JobGrades || k == JobTypes
}

type TaxonomyValue struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Label     string     `json:"label"`
	RetiredAt *time.Time `json:"retiredAt,omitempty"`
}

var (
	ErrTaxonomyNotFound      = errors.New("job posting taxonomy not found")
	ErrTaxonomyValueNotFound = errors.New("job posting taxonomy value not found")
	ErrTaxonomyCodeInUse     = errors.New("job posting taxonomy code is already reserved")
	ErrInvalidTaxonomyValue  = errors.New("invalid job posting taxonomy value")
)
