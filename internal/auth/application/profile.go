package application

import (
	"context"
	"errors"
	"net/mail"
	"net/url"
	"strings"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type ProfileService struct{ repository ports.ProfileRepository }

func NewProfileService(repository ports.ProfileRepository) (*ProfileService, error) {
	if repository == nil {
		return nil, errors.New("profile repository must not be nil")
	}
	return &ProfileService{repository: repository}, nil
}

func (s *ProfileService) GetCandidate(ctx context.Context, id string) (domain.CandidateProfile, error) {
	if id == "" {
		return domain.CandidateProfile{}, domain.ErrProfileNotFound
	}
	return s.repository.GetCandidateProfile(ctx, id)
}

func (s *ProfileService) CreateCandidateShare(ctx context.Context, id string) (string, error) {
	return s.repository.CreateCandidateProfileShare(ctx, id)
}

func (s *ProfileService) StopCandidateSharing(ctx context.Context, id string) error {
	return s.repository.StopCandidateProfileSharing(ctx, id)
}

func (s *ProfileService) GetSharedCandidate(ctx context.Context, token string) (domain.SharedCandidateProfile, error) {
	return s.repository.GetSharedCandidateProfile(ctx, token)
}

func (s *ProfileService) GetCompany(ctx context.Context, id string, includePrivate bool) (domain.CompanyProfile, error) {
	if id == "" {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	return s.repository.GetCompanyProfile(ctx, id, includePrivate)
}

func (s *ProfileService) ListCompanyInterviewers(ctx context.Context, companyID string, limit, offset int32) ([]domain.InterviewerProfile, int64, error) {
	if companyID == "" || limit < 1 || limit > 100 || offset < 0 {
		return nil, 0, domain.ErrInvalidProfile
	}
	return s.repository.ListCompanyInterviewers(ctx, companyID, limit, offset)
}

func (s *ProfileService) GetInterviewer(ctx context.Context, id string) (domain.InterviewerProfile, error) {
	if id == "" {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	return s.repository.GetInterviewerProfile(ctx, id)
}

func (s *ProfileService) GetInterviewerForAdmin(ctx context.Context, id string) (domain.InterviewerProfile, error) {
	if id == "" {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	repository, ok := s.repository.(interface {
		GetAdminInterviewerProfile(context.Context, string) (domain.InterviewerProfile, error)
	})
	if !ok {
		return domain.InterviewerProfile{}, errors.New("administrator interviewer profile read is unavailable")
	}
	return repository.GetAdminInterviewerProfile(ctx, id)
}

func (s *ProfileService) GetCandidateForCompanyApplication(ctx context.Context, companyID, applicationID string) (domain.EmployerCandidateProfile, error) {
	if companyID == "" || applicationID == "" {
		return domain.EmployerCandidateProfile{}, domain.ErrProfileNotFound
	}
	repository, ok := s.repository.(interface {
		GetCandidateForCompanyApplication(context.Context, string, string) (domain.EmployerCandidateProfile, error)
	})
	if !ok {
		return domain.EmployerCandidateProfile{}, errors.New("company candidate profile projection is unavailable")
	}
	return repository.GetCandidateForCompanyApplication(ctx, companyID, applicationID)
}

func (s *ProfileService) GetPublicCompany(ctx context.Context, id string) (domain.CompanyProfile, error) {
	if id == "" {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	profile, err := s.repository.GetPublicCompanyProfile(ctx, id)
	if err != nil {
		return domain.CompanyProfile{}, err
	}
	if repository, ok := s.repository.(interface {
		ListPublicCompanyPostings(context.Context, string) ([]domain.PublicCompanyPosting, error)
	}); ok {
		profile.Postings, err = repository.ListPublicCompanyPostings(ctx, id)
		if err != nil {
			return domain.CompanyProfile{}, err
		}
	}
	return profile, nil
}

func (s *ProfileService) UpdateCandidate(ctx context.Context, id string, patch domain.CandidateProfilePatch) (domain.CandidateProfile, error) {
	if id == "" || patch.Name != nil && !domain.ValidateProfileText(*patch.Name, 100) ||
		patch.PhoneNumber != nil && len([]rune(*patch.PhoneNumber)) > 50 ||
		patch.Gender != nil && len([]rune(*patch.Gender)) > 50 ||
		patch.Nationality != nil && len([]rune(*patch.Nationality)) > 100 ||
		patch.Address != nil && len([]rune(*patch.Address)) > 500 ||
		patch.Biography != nil && len([]rune(*patch.Biography)) > 5000 ||
		patch.YearsOfExperience != nil && *patch.YearsOfExperience < 0 ||
		!validURLs(patch.GithubProfile, patch.LinkedinProfile, patch.PortfolioLink) {
		return domain.CandidateProfile{}, domain.ErrInvalidProfile
	}
	return s.repository.UpdateCandidateProfile(ctx, id, patch)
}

func (s *ProfileService) UpdateCompany(ctx context.Context, id string, patch domain.CompanyProfilePatch) (domain.CompanyProfile, error) {
	if id == "" || !companyPatchHasFields(patch) || patch.LegalName != nil && !domain.ValidateProfileText(*patch.LegalName, 255) ||
		patch.DisplayName != nil && len([]rune(*patch.DisplayName)) > 255 ||
		patch.Description != nil && len([]rune(*patch.Description)) > 5000 ||
		patch.ContactPhone != nil && len([]rune(*patch.ContactPhone)) > 50 ||
		patch.ContactEmail != nil && !validEmail(*patch.ContactEmail) ||
		!validURLs(patch.WebsiteLink, patch.LogoURL, patch.LinkedinProfile) {
		return domain.CompanyProfile{}, domain.ErrInvalidProfile
	}

	return s.repository.UpdateCompanyProfile(ctx, id, patch)
}

func companyPatchHasFields(p domain.CompanyProfilePatch) bool {
	return p.LegalName != nil || p.DisplayName != nil || p.ClearDisplayName ||
		p.Description != nil || p.ClearDescription || p.WebsiteLink != nil || p.ClearWebsiteLink ||
		p.LogoURL != nil || p.ClearLogoURL || p.ContactPhone != nil || p.ClearContactPhone ||
		p.ContactEmail != nil || p.ClearContactEmail || p.LinkedinProfile != nil || p.ClearLinkedinProfile
}

func (s *ProfileService) UpdateInterviewer(ctx context.Context, id, name string) (domain.InterviewerProfile, error) {
	if id == "" || !domain.ValidateProfileText(name, 100) {
		return domain.InterviewerProfile{}, domain.ErrInvalidProfile
	}
	return s.repository.UpdateInterviewerProfile(ctx, id, strings.TrimSpace(name))
}

func validEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && !strings.ContainsAny(value, " \r\n")
}

func validURLs(values ...*string) bool {
	for _, value := range values {
		if value == nil {
			continue
		}
		parsed, err := url.ParseRequestURI(*value)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return false
		}
	}
	return true
}
