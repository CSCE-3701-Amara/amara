package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

type OfferRepository struct {
	pool *pgxpool.Pool
}

func NewOfferRepository(pool *pgxpool.Pool) *OfferRepository {
	return &OfferRepository{pool: pool}
}

const offerOwner = `(a.cand_id = nullif($1::text, '')::uuid OR j.company_id = nullif($2::text, '')::uuid)`
const currentOfferStatus = `CASE WHEN o.status = 'pending' AND o.response_deadline <= statement_timestamp()
	THEN 'expired' ELSE o.status END`
const offerCoreColumns = `o.id, o.application_id, o.job_title, o.compensation_summary,
	to_char(o.proposed_start_date, 'YYYY-MM-DD'), o.response_deadline, o.message, `
const offerResponseColumns = `, o.response, o.responded_at, o.withdrawn_at, o.created_at, o.updated_at`
const offerColumns = offerCoreColumns + `o.status` + offerResponseColumns
const visibleOfferColumns = offerCoreColumns + currentOfferStatus + offerResponseColumns

func scanOffer(row pgx.Row) (domain.Offer, error) {
	var o domain.Offer
	err := row.Scan(&o.ID, &o.ApplicationID, &o.JobTitle, &o.CompensationSummary, &o.ProposedStartDate,
		&o.ResponseDeadline, &o.Message, &o.Status, &o.Response, &o.RespondedAt, &o.WithdrawnAt, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrOfferNotFound
	}
	return o, err
}

func (r *OfferRepository) List(ctx context.Context, viewer domain.OfferViewer, q domain.OfferQuery) ([]domain.Offer, int, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT statement_timestamp()`).Scan(&now); err != nil {
		return nil, 0, err
	}
	if q.ApplicationID != "" {
		var owned bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM applications a JOIN job_postings j ON j.id = a.posting_id
			WHERE `+offerOwner+` AND a.id = $3::text::uuid)`, viewer.CandidateID, viewer.CompanyID, q.ApplicationID).Scan(&owned)
		if err != nil {
			return nil, 0, err
		}
		if !owned {
			return nil, 0, domain.ErrOfferNotFound
		}
	}
	const statusAt = `CASE WHEN o.status = 'pending' AND o.response_deadline <= $5 THEN 'expired' ELSE o.status END`
	const filter = ` FROM offers o JOIN applications a ON a.id = o.application_id JOIN job_postings j ON j.id = a.posting_id
		WHERE ` + offerOwner + ` AND ($3::text = '' OR a.id = nullif($3::text, '')::uuid)
		AND ($4::text = '' OR ` + statusAt + ` = $4)`
	args := []any{viewer.CandidateID, viewer.CompanyID, q.ApplicationID, q.Status, now}
	var total int
	if err := tx.QueryRow(ctx, `SELECT count(*)`+filter, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT `+offerCoreColumns+statusAt+offerResponseColumns+filter+
		` ORDER BY o.id LIMIT $6 OFFSET $7`, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]domain.Offer, 0, q.Limit)
	for rows.Next() {
		item, err := scanOffer(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, tx.Commit(ctx)
}

func (r *OfferRepository) Get(ctx context.Context, viewer domain.OfferViewer, offerID string) (domain.Offer, error) {
	return scanOffer(r.pool.QueryRow(ctx, `SELECT `+visibleOfferColumns+
		` FROM offers o JOIN applications a ON a.id = o.application_id JOIN job_postings j ON j.id = a.posting_id
		WHERE `+offerOwner+` AND o.id = $3::text::uuid`, viewer.CandidateID, viewer.CompanyID, offerID))
}

func (r *OfferRepository) Respond(ctx context.Context, candidateID, offerID, response string) (domain.Offer, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Offer{}, err
	}
	defer tx.Rollback(ctx)
	var applicationID string
	err = tx.QueryRow(ctx, `SELECT a.id FROM applications a JOIN offers o ON o.application_id = a.id
		WHERE a.cand_id = $1::text::uuid AND o.id = $2::text::uuid FOR UPDATE OF a`, candidateID, offerID).Scan(&applicationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Offer{}, domain.ErrOfferNotFound
	}
	if err != nil {
		return domain.Offer{}, err
	}
	offer, err := scanOffer(tx.QueryRow(ctx, `SELECT `+offerColumns+` FROM offers o WHERE o.id = $1::text::uuid FOR UPDATE`, offerID))
	if err != nil {
		return domain.Offer{}, err
	}
	switch offer.Status {
	case response:
		return offer, tx.Commit(ctx)
	case "expired":
		return domain.Offer{}, domain.ErrOfferExpired
	case "pending":
	default:
		return domain.Offer{}, domain.ErrOfferConflict
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return domain.Offer{}, err
	}
	if !now.Before(offer.ResponseDeadline) {
		if _, err := tx.Exec(ctx, `UPDATE offers SET status = 'expired', updated_at = $2 WHERE id = $1::text::uuid`, offerID, now); err != nil {
			return domain.Offer{}, err
		}
		if err := syncOfferApplication(ctx, tx, applicationID, "offer_expired", now); err != nil {
			return domain.Offer{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.Offer{}, err
		}
		return domain.Offer{}, domain.ErrOfferExpired
	}
	offer, err = scanOffer(tx.QueryRow(ctx, `UPDATE offers o SET status = $2, response = $2, responded_at = $3, updated_at = $3
		WHERE id = $1::text::uuid RETURNING `+offerColumns, offerID, response, now))
	if err != nil {
		return domain.Offer{}, err
	}
	if err := syncOfferApplication(ctx, tx, applicationID, "offer_"+response, now); err != nil {
		return domain.Offer{}, err
	}
	return offer, tx.Commit(ctx)
}

func syncOfferApplication(ctx context.Context, tx pgx.Tx, applicationID, status string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE applications SET status = $2, updated_at = $3::timestamptz
		WHERE id = $1::text::uuid`, applicationID, status, now)
	return err
}

func (r *OfferRepository) Create(ctx context.Context, companyID, applicationID string, request domain.OfferCreate) (domain.Offer, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Offer{}, err
	}
	defer tx.Rollback(ctx)
	var postingID, jobTitle string
	var capacity *int
	err = tx.QueryRow(ctx, `SELECT j.id, j.title, j.open_positions FROM job_postings j
		JOIN applications a ON a.posting_id = j.id WHERE a.id = $1::text::uuid
		AND j.company_id = $2::text::uuid AND j.deleted_at IS NULL FOR UPDATE OF j`,
		applicationID, companyID).Scan(&postingID, &jobTitle, &capacity)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Offer{}, domain.ErrOfferNotFound
	}
	if err != nil {
		return domain.Offer{}, err
	}
	var applicationStatus string
	err = tx.QueryRow(ctx, `SELECT coalesce(status, '') FROM applications
		WHERE id = $1::text::uuid FOR UPDATE`, applicationID).Scan(&applicationStatus)
	if err != nil {
		return domain.Offer{}, err
	}
	if applicationStatus != "finalist" {
		return domain.Offer{}, domain.ErrOfferConflict
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return domain.Offer{}, err
	}
	request.ResponseDeadline = request.ResponseDeadline.Truncate(time.Microsecond)
	if !now.Before(request.ResponseDeadline) {
		return domain.Offer{}, domain.ErrOfferDeadlineInvalid
	}
	var pending bool
	var allocated int
	err = tx.QueryRow(ctx, `SELECT coalesce(bool_or(o.application_id = $2::text::uuid AND o.status = 'pending'), false),
		count(*) FILTER (WHERE o.status = 'accepted' OR (o.status = 'pending' AND o.response_deadline > $3))
		FROM offers o JOIN applications a ON a.id = o.application_id WHERE a.posting_id = $1::text::uuid`,
		postingID, applicationID, now).Scan(&pending, &allocated)
	if err != nil {
		return domain.Offer{}, err
	}
	if pending {
		return domain.Offer{}, domain.ErrOfferConflict
	}
	if capacity == nil {
		return domain.Offer{}, domain.ErrOfferCapacityUnavailable
	}
	var confirmedAt *time.Time
	if allocated >= *capacity {
		if !request.ConfirmCapacityExceeded {
			return domain.Offer{}, domain.ErrOfferCapacityExceeded
		}
		confirmedAt = &now
	}
	offer, err := scanOffer(tx.QueryRow(ctx, `INSERT INTO offers AS o (id, application_id, job_title, compensation_summary,
		proposed_start_date, response_deadline, message, capacity_confirmed_at, created_at)
		VALUES (gen_random_uuid(), $1::text::uuid, $2, $3, $4::text::date, $5, $6, $7, $8) RETURNING `+offerColumns,
		applicationID, jobTitle, request.CompensationSummary, request.ProposedStartDate, request.ResponseDeadline, request.Message, confirmedAt, now))
	if err != nil {
		return domain.Offer{}, err
	}
	if err := syncOfferApplication(ctx, tx, applicationID, "offer_pending", now); err != nil {
		return domain.Offer{}, err
	}
	return offer, tx.Commit(ctx)
}

func (r *OfferRepository) ExpireDue(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `WITH due AS (
		SELECT a.id AS application_id, o.id AS offer_id FROM offers o JOIN applications a ON a.id = o.application_id
		WHERE o.status = 'pending' AND o.response_deadline <= statement_timestamp()
		ORDER BY o.response_deadline, o.id LIMIT 100 FOR UPDATE OF a SKIP LOCKED
	), expired AS (
		UPDATE offers o SET status = 'expired', updated_at = statement_timestamp()
		FROM due WHERE o.id = due.offer_id AND o.status = 'pending' RETURNING o.application_id
	)
	UPDATE applications a SET status = 'offer_expired', updated_at = statement_timestamp()
	FROM expired WHERE a.id = expired.application_id AND a.status = 'offer_pending'`)
	return err
}
