package domain

type AdminReport struct {
	CountsByStatus                    map[string]int64 `json:"countsByStatus"`
	ApplicationCountsByStatus         map[string]int64 `json:"applicationCountsByStatus"`
	CompanyRegistrationCountsByStatus map[string]int64 `json:"companyRegistrationCountsByStatus"`
	AccountCounts                     map[string]int64 `json:"accountCounts"`
}
