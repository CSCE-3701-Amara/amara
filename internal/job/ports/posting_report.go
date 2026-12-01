package ports

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
)

// PostingReportRepository loads cross-company administrative metrics.
type PostingReportRepository interface {
	Load(context.Context) (domain.AdminReport, error)
}
