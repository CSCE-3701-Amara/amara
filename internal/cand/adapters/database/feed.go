package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

const activeCompany = `c.deleted_at IS NULL AND c.deactivated_at IS NULL AND COALESCE(c.banned, FALSE) = FALSE`
const feedCompanyName = `COALESCE(NULLIF(c.display_name, ''), c.legal_name)`

// Publication controls discovery; the application opening time is enforced by admission.
const visiblePosting = `status = 'published' AND deleted_at IS NULL AND published_at IS NOT NULL
	AND (application_deadline IS NULL OR application_deadline > (now() AT TIME ZONE 'UTC'))
	AND EXISTS (SELECT 1 FROM companies c WHERE c.id = job_postings.company_id AND ` + activeCompany + `)`

const postingHasCapacity = `(max_applications IS NULL OR max_applications > (
	SELECT count(*) FROM applications a WHERE a.posting_id = job_postings.id))`

// JobFeedRepository reads candidate-visible postings from PostgreSQL.
type JobFeedRepository struct {
	pool *pgxpool.Pool
}

func NewJobFeedRepository(pool *pgxpool.Pool) *JobFeedRepository {
	return &JobFeedRepository{pool: pool}
}

func (r *JobFeedRepository) ListPublished(ctx context.Context, filter ports.JobFeedQuery) (ports.JobFeedResult, error) {
	if r == nil || r.pool == nil {
		return ports.JobFeedResult{}, fmt.Errorf("candidate feed database is not configured")
	}
	args := []any{}
	where := []string{visiblePosting}
	if filter.Interest != ports.FeedSaved {
		where = append(where, postingHasCapacity)
	}
	add := func(expression string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(expression, len(args)))
	}
	switch filter.Interest {
	case ports.FeedSaved:
		add(`EXISTS (SELECT 1 FROM candidate_saved_postings saved
			WHERE saved.candidate_id = $%d AND saved.posting_id = job_postings.id)`, filter.CandidateID)
	case ports.FeedFollowing:
		add(`EXISTS (SELECT 1 FROM candidate_company_follows follows
			WHERE follows.candidate_id = $%d AND follows.company_id = job_postings.company_id)`, filter.CandidateID)
	}
	if filter.Keyword != "" {
		args = append(args, "%"+likeEscaper.Replace(filter.Keyword)+"%")
		keyword := fmt.Sprintf("$%d", len(args))
		where = append(where, `(
			title ILIKE `+keyword+` ESCAPE '\'
			OR COALESCE(description, '') ILIKE `+keyword+` ESCAPE '\'
			OR EXISTS (SELECT 1 FROM unnest(tags) AS posting_tag(value) WHERE posting_tag.value ILIKE `+keyword+` ESCAPE '\')
			OR EXISTS (SELECT 1 FROM job_posting_amarat skill
				WHERE skill.posting_id = job_postings.id AND skill.amara_title ILIKE `+keyword+` ESCAPE '\')
			OR EXISTS (SELECT 1 FROM job_posting_requirements requirement
				WHERE requirement.posting_id = job_postings.id AND requirement.requirement_text ILIKE `+keyword+` ESCAPE '\')
			OR EXISTS (SELECT 1 FROM companies c WHERE c.id = job_postings.company_id
				AND `+feedCompanyName+` ILIKE `+keyword+` ESCAPE '\')
		)`)
	}
	if filter.Title != "" {
		// Match the search text literally: "%" and "_" are not wildcards here.
		add(`title ILIKE $%d ESCAPE '\'`, "%"+likeEscaper.Replace(filter.Title)+"%")
	}
	if filter.Company != "" {
		add(`EXISTS (SELECT 1 FROM companies c WHERE c.id = job_postings.company_id
			AND `+feedCompanyName+` ILIKE $%d ESCAPE '\')`, "%"+likeEscaper.Replace(filter.Company)+"%")
	}
	if filter.Language != "" {
		add("language = $%d", filter.Language)
	}
	if filter.Currency != "" {
		add("lower(btrim(currency)) = lower($%d)", filter.Currency)
	}
	if filter.SeniorityLevel != "" {
		add("lower(btrim(seniority_level)) = lower($%d)", filter.SeniorityLevel)
	}
	if filter.EmploymentType != "" {
		add("lower(btrim(employment_type)) = lower($%d)", filter.EmploymentType)
	}
	if filter.Location != "" {
		add("location ILIKE $%d", "%"+filter.Location+"%")
	}
	if filter.SalaryMin != nil || filter.SalaryMax != nil {
		where = append(where, "salary_visible IS TRUE")
	}
	if filter.SalaryMin != nil {
		add("(salary_max IS NULL OR salary_max >= $%d)", *filter.SalaryMin)
	}
	if filter.SalaryMax != nil {
		add("(salary_min IS NULL OR salary_min <= $%d)", *filter.SalaryMax)
	}
	if filter.AfterPublishedAt != nil {
		args = append(args, *filter.AfterPublishedAt, filter.AfterPostingID)
		where = append(where, fmt.Sprintf("(published_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	args = append(args, filter.Limit+1)
	full := "FALSE"
	if filter.Interest == ports.FeedSaved {
		full = "NOT " + postingHasCapacity
	}
	query := `SELECT id, company_id,
		(SELECT ` + feedCompanyName + ` FROM companies c WHERE c.id = job_postings.company_id),
		title, description, language, currency, seniority_level, employment_type, work_mode, location, tags,
		salary_min, salary_max, salary_visible, open_positions, application_opening, application_deadline,
		max_applications, minimum_years_of_experience, ` + full + `, status, last_autosaved_at, published_at, archived_at, created_at, updated_at, deleted_at
	FROM job_postings WHERE ` + strings.Join(where, " AND ") + fmt.Sprintf(" ORDER BY published_at DESC, id DESC LIMIT $%d", len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return ports.JobFeedResult{}, fmt.Errorf("query candidate job feed: %w", err)
	}
	defer rows.Close()

	postings := make([]domain.FeedPosting, 0, filter.Limit+1)
	for rows.Next() {
		var posting domain.FeedPosting
		if err := rows.Scan(
			&posting.ID, &posting.CompanyID, &posting.CompanyName, &posting.Title, &posting.Description,
			&posting.Language, &posting.Currency, &posting.SeniorityLevel, &posting.EmploymentType,
			&posting.WorkMode, &posting.Location, &posting.Tags, &posting.SalaryMin, &posting.SalaryMax, &posting.SalaryVisible,
			&posting.OpenPositions, &posting.ApplicationOpening, &posting.ApplicationDeadline,
			&posting.MaxApplications, &posting.MinimumYearsOfExperience, &posting.ApplicationsFull, &posting.Status, &posting.LastAutosavedAt, &posting.PublishedAt,
			&posting.ArchivedAt, &posting.CreatedAt, &posting.UpdatedAt, &posting.DeletedAt,
		); err != nil {
			return ports.JobFeedResult{}, fmt.Errorf("scan candidate job feed row: %w", err)
		}
		postings = append(postings, posting)
	}
	if err := rows.Err(); err != nil {
		return ports.JobFeedResult{}, fmt.Errorf("read candidate job feed rows: %w", err)
	}
	result := ports.JobFeedResult{Postings: postings}
	if len(postings) > filter.Limit {
		result.HasMore = true
		result.Postings = postings[:filter.Limit]
	}
	return result, nil
}
