package ports

import "context"

// PostingReportRepository counts non-deleted postings by their stored status.
type PostingReportRepository interface {
	CountByStatus(context.Context) (map[string]int64, error)
}
