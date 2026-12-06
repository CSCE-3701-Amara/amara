package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

type ModuleRepository struct {
	pool *pgxpool.Pool
}

func NewModuleRepository(pool *pgxpool.Pool) *ModuleRepository {
	return &ModuleRepository{pool: pool}
}

const moduleColumns = "id::text, COALESCE(company_id::text, ''), copied_from_module_id::text, published, authoring_definition, platform_template"

func scanModule(row pgx.Row) (domain.Module, error) {
	var module domain.Module
	err := row.Scan(&module.ID, &module.CompanyID, &module.CopiedFrom, &module.Published, &module.Definition, &module.Shared)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrModuleNotFound
	}
	return module, err
}

func (r *ModuleRepository) Create(ctx context.Context, company string, d domain.Definition) (domain.Module, error) {
	return scanModule(r.pool.QueryRow(ctx, `
		INSERT INTO modules (id, company_id, name, description, type, active_time_limit, completion_window, published, authoring_definition)
		SELECT gen_random_uuid(), owner.id, $2, $3, $4, make_interval(mins => $5), make_interval(days => $6), false, $7
		FROM (SELECT id FROM companies WHERE id = $1::text::uuid AND deleted_at IS NULL FOR SHARE) AS owner
		RETURNING `+moduleColumns, company, d.Name, d.Description, d.Type, d.ActiveMinutes, d.CompletionWindowDays, d))
}

func (r *ModuleRepository) Get(ctx context.Context, company, id string) (domain.Module, error) {
	return scanModule(r.pool.QueryRow(ctx, `
		SELECT `+moduleColumns+` FROM modules
		WHERE id = $1::text::uuid AND (company_id = $2::text::uuid OR (platform_template AND published)) AND authoring_definition IS NOT NULL`, id, company))
}

func (r *ModuleRepository) Update(ctx context.Context, company, id string, d domain.Definition) (domain.Module, error) {
	module, err := scanModule(r.pool.QueryRow(ctx, `
		UPDATE modules SET name = $3, description = $4, type = $5,
			active_time_limit = make_interval(mins => $6), completion_window = make_interval(days => $7),
			authoring_definition = $8, updated_at = now()
		WHERE id = $1::text::uuid AND company_id = $2::text::uuid
			AND authoring_definition IS NOT NULL AND published = false AND copied_from_module_id IS NULL
		RETURNING `+moduleColumns, id, company, d.Name, d.Description, d.Type, d.ActiveMinutes, d.CompletionWindowDays, d))
	if errors.Is(err, domain.ErrModuleNotFound) {
		if _, getErr := r.Get(ctx, company, id); getErr != nil {
			return domain.Module{}, getErr
		}
		return domain.Module{}, domain.ErrModuleLocked
	}
	return module, err
}

func (r *ModuleRepository) Delete(ctx context.Context, company, id string) error {
	result, err := r.pool.Exec(ctx, `
		DELETE FROM modules
		WHERE id = $1::text::uuid AND company_id = $2::text::uuid
		  AND authoring_definition IS NOT NULL AND published = false AND copied_from_module_id IS NULL`, id, company)
	var constraint *pgconn.PgError
	if errors.As(err, &constraint) && constraint.Code == "23503" {
		return domain.ErrModuleInUse
	}
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		if _, err := r.Get(ctx, company, id); err != nil {
			return err
		}
		return domain.ErrModuleLocked
	}
	return nil
}

type ModuleSummary struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Type         string   `json:"type"`
	Published    bool     `json:"published"`
	Shared       bool     `json:"shared"`
	AmaratTitles []string `json:"amaratTitles,omitempty"`
}

func (r *ModuleRepository) List(ctx context.Context, company string, library bool) ([]ModuleSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, name, COALESCE(description, ''), type, published, platform_template,
			ARRAY(SELECT award->>'name' FROM jsonb_array_elements(
				COALESCE(NULLIF(authoring_definition->'amarat','null'::jsonb),'[]'::jsonb)) award
				WHERE award->>'name' <> '')
		FROM modules
		WHERE authoring_definition IS NOT NULL AND
			(company_id = $1::text::uuid OR (platform_template AND published)) AND (NOT $2 OR published)
		ORDER BY name, id`, company, library)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ModuleSummary, 0)
	for rows.Next() {
		var item ModuleSummary
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Type, &item.Published, &item.Shared, &item.AmaratTitles); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ModuleRepository) Copy(ctx context.Context, company, id string) (domain.Module, error) {
	return scanModule(r.pool.QueryRow(ctx, `
		INSERT INTO modules (id, company_id, name, description, type, active_time_limit, completion_window,
			published, authoring_definition, copied_from_module_id)
		SELECT gen_random_uuid(), $2::text::uuid, name, description, type, active_time_limit, completion_window,
			false, authoring_definition, id
		FROM modules WHERE id = $1::text::uuid AND (company_id = $2::text::uuid OR platform_template) AND published AND authoring_definition IS NOT NULL
		RETURNING `+moduleColumns, id, company))
}

type problemQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (r *ModuleRepository) Problems(ctx context.Context, company string) ([]domain.LibraryProblem, error) {
	return listProblems(ctx, r.pool, company)
}

func listProblems(ctx context.Context, db problemQuerier, company string) ([]domain.LibraryProblem, error) {
	rows, err := db.Query(ctx, `
		SELECT m.id::text, q.position - 1, q.item->>'prompt', q.item->>'difficulty'
		FROM modules m
		CROSS JOIN LATERAL jsonb_array_elements(m.authoring_definition->'questions')
			WITH ORDINALITY AS q(item, position)
		WHERE (m.company_id = $1::text::uuid OR m.platform_template) AND m.published AND q.item->>'format' = 'code'
		ORDER BY m.id, q.position`, company)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	problems := make([]domain.LibraryProblem, 0)
	for rows.Next() {
		var problem domain.LibraryProblem
		if err := rows.Scan(&problem.ModuleID, &problem.Position, &problem.Prompt, &problem.Difficulty); err != nil {
			return nil, err
		}
		problems = append(problems, problem)
	}
	return problems, rows.Err()
}

func (r *ModuleRepository) Publish(ctx context.Context, company, id string) (domain.Module, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Module{}, err
	}
	defer tx.Rollback(ctx)
	module, err := scanModule(tx.QueryRow(ctx, `
		SELECT `+moduleColumns+` FROM modules
		WHERE id = $1::text::uuid AND company_id = $2::text::uuid AND authoring_definition IS NOT NULL
		FOR UPDATE`, id, company))
	if err != nil {
		return domain.Module{}, err
	}
	if module.CopiedFrom != nil {
		return domain.Module{}, domain.ErrModuleLocked
	}
	if module.Published {
		return module, nil
	}

	if err := prepareModuleDefinition(ctx, tx, company, &module.Definition); err != nil {
		return domain.Module{}, err
	}

	_, err = tx.Exec(ctx, `UPDATE modules SET published = true, updated_at = now(),
		authoring_definition = $2 WHERE id = $1::text::uuid`, id, module.Definition)
	if err != nil {
		return domain.Module{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Module{}, err
	}
	module.Published = true
	return module, nil
}

func prepareModuleDefinition(ctx context.Context, tx pgx.Tx, company string, definition *domain.Definition) error {
	var err error
	for _, ref := range definition.QuestionVersions {
		if ref.Revision < 1 {
			return &domain.InvalidModuleError{Reason: "question reference requires a published revision"}
		}
		var question domain.Question
		err = tx.QueryRow(ctx, `SELECT v.definition FROM question_bank_items q JOIN question_bank_revisions v ON v.question_id=q.id AND v.revision=$3 AND v.published_at IS NOT NULL WHERE q.id=$1::uuid AND (q.company_id=$2::uuid OR q.visibility='platform')`, ref.ID, company, ref.Revision).Scan(&question)
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.InvalidModuleError{Reason: "a selected question is unavailable or its published revision changed"}
		}
		if err != nil {
			return err
		}
		definition.Questions = append(definition.Questions, question)
	}
	var problems []domain.LibraryProblem
	if definition.Library != nil {
		problems, err = listProblems(ctx, tx, company)
		if err != nil {
			return err
		}
	}
	if err := definition.ValidatePublication(problems); err != nil {
		return &domain.InvalidModuleError{Reason: err.Error()}
	}
	if definition.Library != nil && len(definition.Library.DifficultyMix) > 0 {
		for _, problem := range problems {
			if definition.Library.DifficultyMix[problem.Difficulty] > 0 {
				definition.Library.Pool = append(definition.Library.Pool, problem.ProblemRef)
			}
		}
	}

	return nil
}

// QuestionVersion is a company-owned revision in the reusable question bank.
type QuestionVersion struct {
	ID         string          `json:"id"`
	CompanyID  string          `json:"company_id"`
	Title      string          `json:"title"`
	Type       string          `json:"type"`
	Tags       []string        `json:"tags"`
	Revision   int             `json:"revision"`
	Published  bool            `json:"published"`
	Current    bool            `json:"current"`
	Definition domain.Question `json:"question"`
	Shared     bool            `json:"shared"`
}

func (r *ModuleRepository) ListQuestions(ctx context.Context, company, kind, search string) ([]QuestionVersion, error) {
	rows, err := r.pool.Query(ctx, `SELECT q.id::text,coalesce(q.company_id::text,''),v.title,v.kind,v.tags,v.revision,(v.published_at IS NOT NULL),(q.current_revision=v.revision),v.definition,(q.visibility='platform')
	FROM question_bank_items q JOIN question_bank_revisions v ON v.question_id=q.id AND (v.revision=q.current_revision OR v.published_at IS NOT NULL)
	 WHERE (q.company_id=$1::uuid OR q.visibility='platform') AND q.archived_at IS NULL AND ($2='' OR v.kind=$2) AND ($3='' OR v.title ILIKE '%'||$3||'%' OR v.definition->>'prompt' ILIKE '%'||$3||'%') ORDER BY q.visibility,(v.revision=q.current_revision) DESC,v.published_at DESC,q.updated_at DESC,q.id,v.revision DESC`, company, kind, search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]QuestionVersion, 0)
	for rows.Next() {
		var item QuestionVersion
		if err := rows.Scan(&item.ID, &item.CompanyID, &item.Title, &item.Type, &item.Tags, &item.Revision, &item.Published, &item.Current, &item.Definition, &item.Shared); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// PublishedCodingQuestions returns bank revisions that may be recommended.
// The caller sends only title, public prompt, skill tags, and difficulty to the
// provider; this query's definition may also contain private tests and must not
// be serialized directly into an AI request.
func (r *ModuleRepository) PublishedCodingQuestions(ctx context.Context, company string) ([]QuestionVersion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT q.id::text,coalesce(q.company_id::text,''),v.title,v.kind,v.tags,v.revision,
			true,(q.current_revision=v.revision),v.definition,(q.visibility='platform')
		FROM question_bank_items q
		JOIN question_bank_revisions v ON v.question_id=q.id AND v.published_at IS NOT NULL
		WHERE (q.company_id=$1::uuid OR q.visibility='platform')
			AND q.archived_at IS NULL AND v.kind IN ('coding','programming_language')
		ORDER BY (q.visibility='platform'), v.published_at DESC, q.updated_at DESC, q.id, v.revision DESC
		LIMIT 500`, company)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]QuestionVersion, 0)
	for rows.Next() {
		var item QuestionVersion
		if err := rows.Scan(&item.ID, &item.CompanyID, &item.Title, &item.Type, &item.Tags, &item.Revision,
			&item.Published, &item.Current, &item.Definition, &item.Shared); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ModuleRepository) CreateQuestion(ctx context.Context, company string, item QuestionVersion) (QuestionVersion, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return QuestionVersion{}, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO question_bank_items(company_id,title,kind,tags) VALUES($1::uuid,$2,$3,$4) RETURNING id::text`, company, item.Title, item.Type, item.Tags).Scan(&id)
	if err != nil {
		return QuestionVersion{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO question_bank_revisions(question_id,revision,title,kind,tags,definition) VALUES($1::uuid,1,$2,$3,$4,$5)`, id, item.Title, item.Type, item.Tags, item.Definition)
	if err != nil {
		return QuestionVersion{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return QuestionVersion{}, err
	}
	item.ID = id
	item.CompanyID = company
	item.Revision = 1
	item.Published = false
	item.Current = true
	item.Shared = false
	return item, nil
}

func (r *ModuleRepository) UpdateQuestion(ctx context.Context, company, id string, expected int, item QuestionVersion) (QuestionVersion, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return QuestionVersion{}, err
	}
	defer tx.Rollback(ctx)
	var revision int
	err = tx.QueryRow(ctx, `UPDATE question_bank_items SET title=$3,kind=$4,tags=$5,current_revision=current_revision+1,updated_at=now() WHERE id=$1::uuid AND company_id=$2::uuid AND current_revision=$6 AND archived_at IS NULL RETURNING current_revision`, id, company, item.Title, item.Type, item.Tags, expected).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuestionVersion{}, domain.ErrModuleLocked
	}
	if err != nil {
		return QuestionVersion{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO question_bank_revisions(question_id,revision,title,kind,tags,definition) VALUES($1::uuid,$2,$3,$4,$5,$6)`, id, revision, item.Title, item.Type, item.Tags, item.Definition)
	if err != nil {
		return QuestionVersion{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return QuestionVersion{}, err
	}
	item.ID = id
	item.CompanyID = company
	item.Revision = revision
	item.Published = false
	item.Current = true
	item.Shared = false
	return item, nil
}

func (r *ModuleRepository) PublishQuestion(ctx context.Context, company, id string, revision int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var question domain.Question
	if err := tx.QueryRow(ctx, `SELECT v.definition FROM question_bank_items q
		JOIN question_bank_revisions v ON v.question_id=q.id AND v.revision=q.current_revision
		WHERE q.id=$1::uuid AND q.company_id=$2::uuid AND q.current_revision=$3 AND q.archived_at IS NULL
		FOR UPDATE OF q`, id, company, revision).Scan(&question); errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrModuleNotFound
	} else if err != nil {
		return err
	}
	if err := question.ValidateCodingPublication(); err != nil {
		return &domain.InvalidModuleError{Reason: err.Error()}
	}
	if _, err := tx.Exec(ctx, `UPDATE question_bank_items SET published_revision=$2,updated_at=now() WHERE id=$1::uuid`, id, revision); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE question_bank_revisions SET published_at=now() WHERE question_id=$1::uuid AND revision=$2 AND published_at IS NULL`, id, revision); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *ModuleRepository) ArchiveQuestion(ctx context.Context, company, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE question_bank_items SET archived_at=now(),updated_at=now() WHERE id=$1::uuid AND company_id=$2::uuid AND archived_at IS NULL`, id, company)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrModuleNotFound
	}
	return nil
}
