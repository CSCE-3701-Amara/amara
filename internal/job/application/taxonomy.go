package application

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/job/ports"
)

type Taxonomies struct {
	repository ports.TaxonomyRepository
}

func NewTaxonomies(repository ports.TaxonomyRepository) *Taxonomies {
	return &Taxonomies{repository: repository}
}

func (s *Taxonomies) List(ctx context.Context, kind domain.TaxonomyKind, includeRetired bool) ([]domain.TaxonomyValue, error) {
	if !kind.Valid() {
		return nil, domain.ErrTaxonomyNotFound
	}
	return s.repository.List(ctx, kind, includeRetired)
}

func (s *Taxonomies) Create(ctx context.Context, kind domain.TaxonomyKind, code, label string) (domain.TaxonomyValue, error) {
	if !kind.Valid() {
		return domain.TaxonomyValue{}, domain.ErrTaxonomyNotFound
	}
	code = strings.TrimSpace(code)
	label = strings.TrimSpace(label)
	if !validTaxonomyText(code) {
		return domain.TaxonomyValue{}, fmt.Errorf("%w: code must contain 1 to 128 characters without control characters", domain.ErrInvalidTaxonomyValue)
	}
	if !validTaxonomyText(label) {
		return domain.TaxonomyValue{}, fmt.Errorf("%w: label must contain 1 to 128 characters without control characters", domain.ErrInvalidTaxonomyValue)
	}
	return s.repository.Create(ctx, kind, code, label)
}

func (s *Taxonomies) Rename(ctx context.Context, kind domain.TaxonomyKind, id, label string) (domain.TaxonomyValue, error) {
	if !kind.Valid() {
		return domain.TaxonomyValue{}, domain.ErrTaxonomyNotFound
	}
	label = strings.TrimSpace(label)
	if !validTaxonomyText(label) {
		return domain.TaxonomyValue{}, fmt.Errorf("%w: label must contain 1 to 128 characters without control characters", domain.ErrInvalidTaxonomyValue)
	}
	return s.repository.Rename(ctx, kind, id, label)
}

func (s *Taxonomies) Retire(ctx context.Context, kind domain.TaxonomyKind, id string) error {
	if !kind.Valid() {
		return domain.ErrTaxonomyNotFound
	}
	return s.repository.Retire(ctx, kind, id)
}

func validTaxonomyText(value string) bool {
	return value != "" && utf8.RuneCountInString(value) <= 128 && strings.IndexFunc(value, unicode.IsControl) == -1
}
