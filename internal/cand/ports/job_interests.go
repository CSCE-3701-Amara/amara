package ports

import "context"

type JobInterestIDs struct {
	SavedPostingIDs    []string          `json:"saved_posting_ids"`
	FollowedCompanyIDs []string          `json:"followed_company_ids"`
	FollowedCompanies  []FollowedCompany `json:"followed_companies"`
}

type FollowedCompany struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type JobInterestRepository interface {
	ListIDs(ctx context.Context, candidateID string) (JobInterestIDs, error)
	SavePosting(ctx context.Context, candidateID, postingID string) (bool, error)
	UnsavePosting(ctx context.Context, candidateID, postingID string) error
	FollowCompany(ctx context.Context, candidateID, companyID string) (bool, error)
	UnfollowCompany(ctx context.Context, candidateID, companyID string) error
}
