package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type profileQueries interface {
	GetCandidateProfile(context.Context, pgtype.UUID) (sqlc.GetCandidateProfileRow, error)
	CreateCandidateProfileShare(context.Context, pgtype.UUID) (string, error)
	StopCandidateProfileSharing(context.Context, pgtype.UUID) (int64, error)
	GetSharedCandidateProfile(context.Context, pgtype.UUID) (sqlc.GetSharedCandidateProfileRow, error)
	GetCompanyProfile(context.Context, sqlc.GetCompanyProfileParams) (sqlc.GetCompanyProfileRow, error)
	GetPublicCompanyProfile(context.Context, pgtype.UUID) (sqlc.GetPublicCompanyProfileRow, error)
	GetInterviewerProfile(context.Context, pgtype.UUID) (sqlc.GetInterviewerProfileRow, error)
	ListCompanyInterviewers(context.Context, sqlc.ListCompanyInterviewersParams) ([]sqlc.ListCompanyInterviewersRow, error)
	CountCompanyInterviewers(context.Context, pgtype.UUID) (int64, error)
	UpdateCandidateProfile(context.Context, sqlc.UpdateCandidateProfileParams) (sqlc.UpdateCandidateProfileRow, error)
	UpdateCompanyProfile(context.Context, sqlc.UpdateCompanyProfileParams) (sqlc.UpdateCompanyProfileRow, error)
	UpdateInterviewerProfile(context.Context, sqlc.UpdateInterviewerProfileParams) (sqlc.UpdateInterviewerProfileRow, error)
}

type ProfileRepository struct {
	queries profileQueries
	pool    *pgxpool.Pool
}

func NewProfileRepository(pool *pgxpool.Pool) (*ProfileRepository, error) {
	if pool == nil {
		return nil, errors.New("database pool must not be nil")
	}
	return &ProfileRepository{queries: sqlc.New(pool), pool: pool}, nil
}

func (r *ProfileRepository) GetAdminInterviewerProfile(ctx context.Context, id string) (domain.InterviewerProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil || r.pool == nil {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	var profile domain.InterviewerProfile
	var createdAt, updatedAt pgtype.Timestamp
	err = r.pool.QueryRow(ctx, `SELECT i.id::text, i.company_id::text, i.name, i.email,
		i.account_status, i.created_at, i.updated_at FROM interviewers i
		WHERE i.id=$1 AND i.deleted_at IS NULL`, accountID).Scan(&profile.ID, &profile.CompanyID,
		&profile.Name, &profile.Email, &profile.AccountStatus, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.InterviewerProfile{}, fmt.Errorf("get administrator interviewer profile: %w", err)
	}
	profile.CreatedAt = createdAt.Time
	profile.UpdatedAt = timestampPtr(updatedAt)
	return profile, nil
}

func NewProfileRepositoryWithQueries(queries profileQueries) (*ProfileRepository, error) {
	if queries == nil {
		return nil, errors.New("database queries must not be nil")
	}
	return &ProfileRepository{queries: queries}, nil
}

func (r *ProfileRepository) GetCandidateProfile(ctx context.Context, id string) (domain.CandidateProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.CandidateProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.GetCandidateProfile(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CandidateProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.CandidateProfile{}, fmt.Errorf("get candidate profile: %w", err)
	}
	profile := mapCandidateProfileRow(row)
	profile.Amarat = row.Amarat
	return profile, nil
}

func (r *ProfileRepository) GetCompanyProfile(ctx context.Context, id string, includePrivate bool) (domain.CompanyProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.GetCompanyProfile(ctx, sqlc.GetCompanyProfileParams{ID: accountID, IncludePrivate: includePrivate})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.CompanyProfile{}, fmt.Errorf("get company profile: %w", err)
	}
	return mapCompanyProfileRow(row), nil
}

func (r *ProfileRepository) GetPublicCompanyProfile(ctx context.Context, id string) (domain.CompanyProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.GetPublicCompanyProfile(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.CompanyProfile{}, fmt.Errorf("get public company profile: %w", err)
	}
	return mapPublicCompanyProfileRow(row), nil
}

func (r *ProfileRepository) ListPublicCompanyPostings(ctx context.Context, companyID string) ([]domain.PublicCompanyPosting, error) {
	accountID, err := parseUUID(companyID)
	if err != nil || r.pool == nil {
		return nil, domain.ErrProfileNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text, title, description, location, seniority_level,
		employment_type, published_at FROM job_postings p
		WHERE p.company_id=$1 AND p.status='published' AND p.deleted_at IS NULL
		AND p.published_at IS NOT NULL
		AND (p.application_opening IS NULL OR p.application_opening <= (now() AT TIME ZONE 'UTC'))
		AND (p.application_deadline IS NULL OR p.application_deadline > (now() AT TIME ZONE 'UTC'))
		AND (p.max_applications IS NULL OR p.max_applications >
			(SELECT count(*) FROM applications a WHERE a.posting_id=p.id))
		AND EXISTS (SELECT 1 FROM companies c WHERE c.id=p.company_id AND c.approved
			AND c.deleted_at IS NULL AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned,FALSE))
		ORDER BY p.published_at DESC,p.id DESC LIMIT 50`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list public company postings: %w", err)
	}
	defer rows.Close()
	postings := make([]domain.PublicCompanyPosting, 0)
	for rows.Next() {
		var posting domain.PublicCompanyPosting
		var description, location, seniority, employment pgtype.Text
		var publishedAt pgtype.Timestamp
		if err := rows.Scan(&posting.ID, &posting.Title, &description, &location, &seniority, &employment, &publishedAt); err != nil {
			return nil, fmt.Errorf("scan public company posting: %w", err)
		}
		posting.Description = textPtr(description)
		posting.Location = textPtr(location)
		posting.SeniorityLevel = textPtr(seniority)
		posting.EmploymentType = textPtr(employment)
		posting.PublishedAt = publishedAt.Time.UTC()
		postings = append(postings, posting)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read public company postings: %w", err)
	}
	return postings, nil
}

func (r *ProfileRepository) GetCandidateForCompanyApplication(ctx context.Context, companyID, applicationID string) (domain.EmployerCandidateProfile, error) {
	companyUUID, err := parseUUID(companyID)
	if err != nil {
		return domain.EmployerCandidateProfile{}, domain.ErrProfileNotFound
	}
	applicationUUID, err := parseUUID(applicationID)
	if err != nil {
		return domain.EmployerCandidateProfile{}, domain.ErrProfileNotFound
	}
	if r.pool == nil {
		return domain.EmployerCandidateProfile{}, errors.New("profile database is not configured")
	}
	var profile domain.EmployerCandidateProfile
	var candidateID, name, biography, github, linkedin, portfolio pgtype.Text
	var years pgtype.Int4
	err = r.pool.QueryRow(ctx, `SELECT
		COALESCE(pe.anonymous_identifier, md5(a.id::text || ':profile')::uuid)::text,
		CASE WHEN p.id IS NOT NULL AND (NOT COALESCE(p.anonymity_enabled,FALSE) OR r.id IS NOT NULL)
			AND c.deleted_at IS NULL THEN c.id::text END,
		CASE WHEN p.id IS NOT NULL AND (NOT COALESCE(p.anonymity_enabled,FALSE) OR r.id IS NOT NULL)
			AND c.deleted_at IS NULL THEN c.name END,
		c.biography, c.years_of_experience,
		CASE WHEN p.id IS NOT NULL AND (NOT COALESCE(p.anonymity_enabled,FALSE) OR r.id IS NOT NULL) THEN c.github_profile END,
		CASE WHEN p.id IS NOT NULL AND (NOT COALESCE(p.anonymity_enabled,FALSE) OR r.id IS NOT NULL) THEN c.linkedin_profile END,
		CASE WHEN p.id IS NOT NULL AND (NOT COALESCE(p.anonymity_enabled,FALSE) OR r.id IS NOT NULL) THEN c.portfolio_link END,
		ARRAY(SELECT DISTINCT ca.amara_title FROM candidate_amarat ca WHERE ca.cand_id=c.id ORDER BY ca.amara_title)::text[],
		p.id IS NULL OR (COALESCE(p.anonymity_enabled,FALSE) AND r.id IS NULL) AS identity_hidden
		FROM applications a JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id=a.posting_id
		LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
		LEFT JOIN pipeline_versions v ON v.id=pe.pipeline_version_id
		LEFT JOIN pipelines p ON p.id=v.pipeline_id
		LEFT JOIN identity_reveal_records r ON r.application_id=a.id AND r.candidate_id=a.cand_id AND r.revealed_by=j.company_id
		WHERE a.id=$1 AND j.company_id=$2 AND j.deleted_at IS NULL
		AND c.deleted_at IS NULL AND c.deactivated_at IS NULL`, applicationUUID, companyUUID).Scan(
		&profile.AnonymousIdentifier, &candidateID, &name, &biography, &years, &github, &linkedin, &portfolio,
		&profile.Amarat, &profile.IdentityHidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.EmployerCandidateProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.EmployerCandidateProfile{}, fmt.Errorf("project application candidate profile: %w", err)
	}
	profile.CandidateID = textPtr(candidateID)
	profile.Name = textPtr(name)
	profile.Biography = textPtr(biography)
	profile.YearsOfExperience = intPtr(years)
	profile.GithubProfile = textPtr(github)
	profile.LinkedinProfile = textPtr(linkedin)
	profile.PortfolioLink = textPtr(portfolio)
	if profile.Amarat == nil {
		profile.Amarat = []string{}
	}
	return profile, nil
}

func (r *ProfileRepository) GetInterviewerProfile(ctx context.Context, id string) (domain.InterviewerProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.GetInterviewerProfile(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.InterviewerProfile{}, fmt.Errorf("get interviewer profile: %w", err)
	}
	return mapInterviewerProfileValues(row.IID, row.ICompanyID, row.Name, row.Email, row.AccountStatus, row.CreatedAt, row.UpdatedAt), nil
}

func (r *ProfileRepository) ListCompanyInterviewers(ctx context.Context, companyID string, limit, offset int32) ([]domain.InterviewerProfile, int64, error) {
	id, err := parseUUID(companyID)
	if err != nil {
		return nil, 0, domain.ErrProfileNotFound
	}
	rows, err := r.queries.ListCompanyInterviewers(ctx, sqlc.ListCompanyInterviewersParams{
		CompanyID: id, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list company interviewers: %w", err)
	}
	total, err := r.queries.CountCompanyInterviewers(ctx, id)
	if err != nil {
		return nil, 0, fmt.Errorf("count company interviewers: %w", err)
	}
	profiles := make([]domain.InterviewerProfile, 0, len(rows))
	for _, row := range rows {
		profiles = append(profiles, mapInterviewerProfileValues(row.IID, row.ICompanyID, row.Name, row.Email, row.AccountStatus, row.CreatedAt, row.UpdatedAt))
	}
	return profiles, total, nil
}

func (r *ProfileRepository) UpdateCandidateProfile(ctx context.Context, id string, p domain.CandidateProfilePatch) (domain.CandidateProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.CandidateProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.UpdateCandidateProfile(ctx, sqlc.UpdateCandidateProfileParams{
		SetName: p.Name != nil, Name: candidateString(p.Name),
		SetPhoneNumber: p.PhoneNumber != nil, PhoneNumber: candidateString(p.PhoneNumber),
		SetGithubProfile: p.GithubProfile != nil, GithubProfile: candidateString(p.GithubProfile),
		SetLinkedinProfile: p.LinkedinProfile != nil, LinkedinProfile: candidateString(p.LinkedinProfile),
		SetPortfolioLink: p.PortfolioLink != nil, PortfolioLink: candidateString(p.PortfolioLink),
		SetGender: p.Gender != nil, Gender: candidateString(p.Gender),
		SetBirthDate: p.BirthDate != nil, BirthDate: candidateDate(p.BirthDate),
		SetNationality: p.Nationality != nil, Nationality: candidateString(p.Nationality),
		SetAddress: p.Address != nil, Address: candidateString(p.Address),
		SetBiography: p.Biography != nil, Biography: candidateString(p.Biography),
		SetYearsOfExperience: p.YearsOfExperience != nil, YearsOfExperience: candidateInt(p.YearsOfExperience),
		SetAvailable: p.Available != nil, Available: candidateBool(p.Available),
		ID: accountID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CandidateProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.CandidateProfile{}, fmt.Errorf("update candidate profile: %w", err)
	}
	return mapCandidateProfile(row), nil
}

func (r *ProfileRepository) UpdateCompanyProfile(ctx context.Context, id string, p domain.CompanyProfilePatch) (domain.CompanyProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.UpdateCompanyProfile(ctx, sqlc.UpdateCompanyProfileParams{
		SetLegalName: p.LegalName != nil, LegalName: candidateString(p.LegalName),
		SetDisplayName: p.DisplayName != nil || p.ClearDisplayName, DisplayName: nullableString(p.DisplayName, p.ClearDisplayName),
		SetDescription: p.Description != nil || p.ClearDescription, Description: nullableString(p.Description, p.ClearDescription),
		SetWebsiteLink: p.WebsiteLink != nil || p.ClearWebsiteLink, WebsiteLink: nullableString(p.WebsiteLink, p.ClearWebsiteLink),
		SetLogoUrl: p.LogoURL != nil || p.ClearLogoURL, LogoUrl: nullableString(p.LogoURL, p.ClearLogoURL),
		SetContactPhone: p.ContactPhone != nil || p.ClearContactPhone, ContactPhone: nullableString(p.ContactPhone, p.ClearContactPhone),
		SetContactEmail: p.ContactEmail != nil || p.ClearContactEmail, ContactEmail: nullableString(p.ContactEmail, p.ClearContactEmail),
		SetLinkedinProfile: p.LinkedinProfile != nil || p.ClearLinkedinProfile, LinkedinProfile: nullableString(p.LinkedinProfile, p.ClearLinkedinProfile),
		ID: accountID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.CompanyProfile{}, fmt.Errorf("update company profile: %w", err)
	}
	return mapCompanyProfile(row), nil
}

func (r *ProfileRepository) UpdateInterviewerProfile(ctx context.Context, id, name string) (domain.InterviewerProfile, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.UpdateInterviewerProfile(ctx, sqlc.UpdateInterviewerProfileParams{Name: name, ID: accountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.InterviewerProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.InterviewerProfile{}, fmt.Errorf("update interviewer profile: %w", err)
	}
	return domain.InterviewerProfile{
		ID: row.ID, CompanyID: row.CompanyID, Name: row.Name, Email: row.Email,
		AccountStatus: row.AccountStatus, CreatedAt: row.CreatedAt.Time,
		UpdatedAt: timestampPtr(row.UpdatedAt),
	}, nil
}

func mapCandidateProfile(row sqlc.UpdateCandidateProfileRow) domain.CandidateProfile {
	return mapCandidateProfileValues(row.ID, row.Name, row.Email, row.CreatedAt, row.UpdatedAt, row.PhoneNumber, row.GithubProfile, row.LinkedinProfile, row.PortfolioLink, row.Gender, row.BirthDate, row.Nationality, row.Address, row.Biography, row.YearsOfExperience, row.Available)
}

func mapCandidateProfileRow(row sqlc.GetCandidateProfileRow) domain.CandidateProfile {
	return mapCandidateProfileValues(row.ID, row.Name, row.Email, row.CreatedAt, row.UpdatedAt, row.PhoneNumber, row.GithubProfile, row.LinkedinProfile, row.PortfolioLink, row.Gender, row.BirthDate, row.Nationality, row.Address, row.Biography, row.YearsOfExperience, row.Available)
}

func mapCandidateProfileValues(id, name, email string, createdAt, updatedAt pgtype.Timestamp, phoneNumber, githubProfile, linkedinProfile, portfolioLink, gender pgtype.Text, birthDate pgtype.Date, nationality, address, biography pgtype.Text, yearsOfExperience pgtype.Int4, available pgtype.Bool) domain.CandidateProfile {
	return domain.CandidateProfile{
		ID: id, Name: name, Email: email, CreatedAt: createdAt.Time,
		UpdatedAt: timestampPtr(updatedAt), PhoneNumber: phoneNumber.String,
		GithubProfile: githubProfile.String, LinkedinProfile: linkedinProfile.String,
		PortfolioLink: portfolioLink.String, Gender: gender.String,
		BirthDate: datePtr(birthDate), Nationality: nationality.String,
		Address: address.String, Biography: biography.String,
		YearsOfExperience: intPtr(yearsOfExperience), Available: boolPtr(available),
	}
}

func mapCompanyProfile(row sqlc.UpdateCompanyProfileRow) domain.CompanyProfile {
	return mapCompanyProfileValues(row.ID, row.LegalName, row.DisplayName, row.Description, row.WebsiteLink, row.LogoUrl, row.ContactPhone, row.ContactEmail, row.LinkedinProfile, row.Approved)
}

func mapCompanyProfileRow(row sqlc.GetCompanyProfileRow) domain.CompanyProfile {
	return mapCompanyProfileValues(row.ID, row.LegalName, row.DisplayName, row.Description, row.WebsiteLink, row.LogoUrl, row.ContactPhone, row.ContactEmail, row.LinkedinProfile, row.Approved)
}

func mapPublicCompanyProfileRow(row sqlc.GetPublicCompanyProfileRow) domain.CompanyProfile {
	return mapCompanyProfileValues(row.ID, row.LegalName, row.DisplayName, row.Description, row.WebsiteLink, row.LogoUrl, row.ContactPhone, row.ContactEmail, row.LinkedinProfile, row.Approved)
}

func mapCompanyProfileValues(id, legalName string, displayName, description, websiteLink, logoURL, contactPhone, contactEmail, linkedinProfile pgtype.Text, approved bool) domain.CompanyProfile {
	return domain.CompanyProfile{
		ID: id, LegalName: legalName, DisplayName: textPtr(displayName),
		Description: textPtr(description), WebsiteLink: textPtr(websiteLink),
		LogoURL: textPtr(logoURL), ContactPhone: textPtr(contactPhone),
		ContactEmail: textPtr(contactEmail), LinkedinProfile: textPtr(linkedinProfile),
		Approved: approved,
	}
}

func mapInterviewerProfileValues(id, companyID, name, email, status string, createdAt, updatedAt pgtype.Timestamp) domain.InterviewerProfile {
	return domain.InterviewerProfile{
		ID: id, CompanyID: companyID, Name: name, Email: email,
		AccountStatus: status, CreatedAt: createdAt.Time, UpdatedAt: timestampPtr(updatedAt),
	}
}

func candidateString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func nullableString(value *string, clear bool) pgtype.Text {
	if value == nil && clear {
		return pgtype.Text{}
	}
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func candidateDate(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *value, Valid: true}
}

func candidateInt(value *int32) int32 {
	if value == nil {
		return 0
	}
	return int32(*value)
}

func candidateBool(value *bool) bool {
	if value == nil {
		return false
	}
	return *value
}

func timestampPtr(value pgtype.Timestamp) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func datePtr(value pgtype.Date) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func intPtr(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int32)
	return &result
}

func boolPtr(value pgtype.Bool) *bool {
	if !value.Valid {
		return nil
	}
	result := value.Bool
	return &result
}

func textPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}
