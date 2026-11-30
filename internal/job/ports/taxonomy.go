package ports

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
)

type TaxonomyRepository interface {
	List(context.Context, domain.TaxonomyKind, bool) ([]domain.TaxonomyValue, error)
	Create(context.Context, domain.TaxonomyKind, string, string) (domain.TaxonomyValue, error)
	Rename(context.Context, domain.TaxonomyKind, string, string) (domain.TaxonomyValue, error)
	Retire(context.Context, domain.TaxonomyKind, string) error
}
