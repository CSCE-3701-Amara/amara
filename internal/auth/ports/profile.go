package ports

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type ProfileRepository interface {
	GetCandidateProfile(context.Context, string) (domain.CandidateProfile, error)
	CreateCandidateProfileShare(context.Context, string) (string, error)
	StopCandidateProfileSharing(context.Context, string) error
	GetSharedCandidateProfile(context.Context, string) (domain.SharedCandidateProfile, error)
	GetCompanyProfile(context.Context, string, bool) (domain.CompanyProfile, error)
	ListCompanyInterviewers(context.Context, string, int32, int32) ([]domain.InterviewerProfile, int64, error)
	GetInterviewerProfile(context.Context, string) (domain.InterviewerProfile, error)
	GetPublicCompanyProfile(context.Context, string) (domain.CompanyProfile, error)
	UpdateCandidateProfile(context.Context, string, domain.CandidateProfilePatch) (domain.CandidateProfile, error)
	UpdateCompanyProfile(context.Context, string, domain.CompanyProfilePatch) (domain.CompanyProfile, error)
	UpdateInterviewerProfile(context.Context, string, string) (domain.InterviewerProfile, error)
}

type EntityReportRepository interface {
	CreateEntityReport(context.Context, string, domain.AccountType, string, domain.EntityReportCreate) (domain.EntityReport, error)
	ListEntityReports(context.Context, string, int32, int64) (domain.EntityReportPage, error)
	ResolveEntityReport(context.Context, string, string, domain.EntityReportResolution) (domain.EntityReport, error)
}

type SupportingDocumentRepository interface {
	ListCandidateDocuments(context.Context, string, string) ([]domain.SupportingDocument, error)
	GetCandidateDocument(context.Context, string, string, string) (domain.SupportingDocumentContent, error)
	UpdateSupportingDocumentVisibility(context.Context, string, string, string) (domain.SupportingDocument, error)
	ListCompanyDocuments(context.Context, string, string, domain.AccountType) ([]domain.SupportingDocument, error)
	GetCompanyDocument(context.Context, string, string, string, domain.AccountType) (domain.SupportingDocumentContent, error)
	CreateSupportingDocument(context.Context, string, domain.AccountType, string, string, []byte, string) (domain.SupportingDocument, error)
	ListSupportingDocuments(context.Context, string, domain.AccountType) ([]domain.SupportingDocument, error)
	GetSupportingDocument(context.Context, string, domain.AccountType, string) (domain.SupportingDocumentContent, error)
	DeleteSupportingDocument(context.Context, string, domain.AccountType, string) error
}
