package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
const offerResponseColumns = `, o.response, o.responded_at, o.withdrawn_at, o.created_at, o.updated_at, o.deadline_history`
const offerColumns = offerCoreColumns + `o.status` + offerResponseColumns
const visibleOfferColumns = offerCoreColumns + currentOfferStatus + offerResponseColumns

func scanOffer(row pgx.Row) (domain.Offer, error) {
	var o domain.Offer
	err := row.Scan(&o.ID, &o.ApplicationID, &o.JobTitle, &o.CompensationSummary, &o.ProposedStartDate,
		&o.ResponseDeadline, &o.Message, &o.Status, &o.Response, &o.RespondedAt, &o.WithdrawnAt, &o.CreatedAt, &o.UpdatedAt, &o.DeadlineHistory)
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
		return domain.Offer{}, expireLockedOffer(ctx, tx, offer, now)
	}
	offer, err = scanOffer(tx.QueryRow(ctx, `UPDATE offers o SET status = $2, response = $2, responded_at = $3, updated_at = $3
		WHERE id = $1::text::uuid RETURNING `+offerColumns, offerID, response, now))
	if err != nil {
		return domain.Offer{}, err
	}
	if err := syncOfferApplication(ctx, tx, applicationID, "offer_"+response, now); err != nil {
		return domain.Offer{}, err
	}
	if err := enqueueOfferNotice(ctx, tx, offerID, "offer.response", response,
		"Candidate responded to an offer", "Your response to the offer has been recorded.",
		"The candidate responded to the offer. Review the recorded response in the hiring workspace.",
		"Role", offer.JobTitle, response); err != nil {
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
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return domain.Offer{}, err
	}
	request.ResponseDeadline = request.ResponseDeadline.Truncate(time.Microsecond)
	if !now.Before(request.ResponseDeadline) {
		return domain.Offer{}, domain.ErrOfferDeadlineInvalid
	}
	var pendingOfferID, pendingStatus string
	var allocated int
	err = tx.QueryRow(ctx, `SELECT coalesce((SELECT o.id::text FROM offers o WHERE o.application_id=$2::uuid AND o.status='pending' LIMIT 1),''),
		coalesce((SELECT CASE WHEN o.response_deadline<=$3 THEN 'expired' ELSE o.status END FROM offers o WHERE o.application_id=$2::uuid AND o.status='pending' LIMIT 1),''),
		count(*) FILTER (WHERE o.status = 'accepted' OR (o.status = 'pending' AND o.response_deadline > $3))
		FROM offers o JOIN applications a ON a.id = o.application_id WHERE a.posting_id = $1::text::uuid`,
		postingID, applicationID, now).Scan(&pendingOfferID, &pendingStatus, &allocated)
	if err != nil {
		return domain.Offer{}, err
	}
	if pendingOfferID != "" {
		return domain.Offer{}, &domain.ExistingOfferError{ID: pendingOfferID, Status: pendingStatus}
	}
	if applicationStatus != "finalist" {
		return domain.Offer{}, domain.ErrOfferConflict
	}
	if capacity == nil {
		return domain.Offer{}, fmt.Errorf("%w: posting %s", domain.ErrOfferCapacityUnavailable, postingID)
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
	if err := enqueueOfferNotice(ctx, tx, offer.ID, "offer.created", "created",
		"You received a job offer", "A job offer is ready for you to review in AMARA.", "",
		"Role", offer.JobTitle, offer.CompensationSummary); err != nil {
		return domain.Offer{}, err
	}
	return offer, tx.Commit(ctx)
}

// ExtendDeadline updates a pending offer and its reminder schedule in one
// transaction. The deadline history preserves the actor, reason and prior
// value so later extensions remain auditable.
func (r *OfferRepository) ExtendDeadline(ctx context.Context, companyID, actorID, offerID string, extension domain.OfferDeadlineExtension) (domain.Offer, error) {
	if strings.TrimSpace(extension.Reason) == "" || len(extension.Reason) > 2000 || extension.ResponseDeadline.IsZero() {
		return domain.Offer{}, domain.ErrOfferDeadlineInvalid
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Offer{}, err
	}
	defer tx.Rollback(ctx)

	var applicationID string
	err = tx.QueryRow(ctx, `SELECT a.id::text FROM offers o
		JOIN applications a ON a.id=o.application_id JOIN job_postings j ON j.id=a.posting_id
		WHERE o.id=$1::uuid AND j.company_id=$2::uuid AND j.deleted_at IS NULL
		FOR UPDATE OF a`, offerID, companyID).Scan(&applicationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Offer{}, domain.ErrOfferNotFound
	}
	if err != nil {
		return domain.Offer{}, err
	}
	offer, err := scanOffer(tx.QueryRow(ctx, `SELECT `+offerColumns+` FROM offers o
		WHERE o.id=$1::uuid FOR UPDATE`, offerID))
	if err != nil {
		return domain.Offer{}, err
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return domain.Offer{}, err
	}
	deadline := extension.ResponseDeadline.UTC().Truncate(time.Microsecond)
	if offer.Status == "expired" {
		return domain.Offer{}, domain.ErrOfferExpired
	}
	if offer.Status != "pending" {
		return domain.Offer{}, domain.ErrOfferConflict
	}
	if !now.Before(offer.ResponseDeadline) {
		return domain.Offer{}, expireLockedOffer(ctx, tx, offer, now)
	}
	if !deadline.After(offer.ResponseDeadline) || !deadline.After(now) {
		return domain.Offer{}, domain.ErrOfferDeadlineInvalid
	}
	offer, err = scanOffer(tx.QueryRow(ctx, `UPDATE offers o SET response_deadline=$2,
		deadline_history=deadline_history||jsonb_build_array(jsonb_build_object(
			'oldDeadline',response_deadline,'newDeadline',$2::timestamptz,'actorId',$3::uuid,
			'changedAt',$4::timestamptz,'reason',$5::text)),updated_at=$4
		WHERE id=$1::uuid AND status='pending' AND response_deadline>$4
		RETURNING `+offerColumns, offerID, deadline, actorID, now, strings.TrimSpace(extension.Reason)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Offer{}, domain.ErrOfferConflict
		}
		return domain.Offer{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE notifications SET voided_at=statement_timestamp()
		WHERE resource_id=$1::uuid AND event_type='offer.response_reminder' AND voided_at IS NULL
		AND email_status<>'sending'`, offerID); err != nil {
		return domain.Offer{}, err
	}
	if err := enqueueOfferNotice(ctx, tx, offerID, "offer.extended", deadline.Format(time.RFC3339Nano),
		"Offer response deadline extended", "The response deadline for your offer has been extended.", "",
		"New response deadline", deadline.Format(time.RFC3339), strings.TrimSpace(extension.Reason)); err != nil {
		return domain.Offer{}, err
	}
	return offer, tx.Commit(ctx)
}

// Withdraw marks an unexpired pending offer as withdrawn and returns the
// application to the finalist state atomically.
func (r *OfferRepository) Withdraw(ctx context.Context, companyID, offerID string) (domain.Offer, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Offer{}, err
	}
	defer tx.Rollback(ctx)
	var applicationID string
	err = tx.QueryRow(ctx, `SELECT a.id::text FROM offers o
		JOIN applications a ON a.id=o.application_id JOIN job_postings j ON j.id=a.posting_id
		WHERE o.id=$1::uuid AND j.company_id=$2::uuid AND j.deleted_at IS NULL
		FOR UPDATE OF a`, offerID, companyID).Scan(&applicationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Offer{}, domain.ErrOfferNotFound
	}
	if err != nil {
		return domain.Offer{}, err
	}
	offer, err := scanOffer(tx.QueryRow(ctx, `SELECT `+offerColumns+` FROM offers o
		WHERE o.id=$1::uuid FOR UPDATE`, offerID))
	if err != nil {
		return domain.Offer{}, err
	}
	if offer.Status == "withdrawn" {
		return offer, tx.Commit(ctx)
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return domain.Offer{}, err
	}
	if offer.Status == "expired" {
		return domain.Offer{}, domain.ErrOfferExpired
	}
	if offer.Status != "pending" {
		return domain.Offer{}, domain.ErrOfferConflict
	}
	if !now.Before(offer.ResponseDeadline) {
		return domain.Offer{}, expireLockedOffer(ctx, tx, offer, now)
	}
	offer, err = scanOffer(tx.QueryRow(ctx, `UPDATE offers o SET status='withdrawn',withdrawn_at=$2,updated_at=$2
		WHERE id=$1::uuid AND status='pending' AND response_deadline>$2 RETURNING `+offerColumns, offerID, now))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Offer{}, domain.ErrOfferConflict
		}
		return domain.Offer{}, err
	}
	if err := syncOfferApplication(ctx, tx, applicationID, "finalist", now); err != nil {
		return domain.Offer{}, err
	}
	if err := enqueueOfferNotice(ctx, tx, offerID, "offer.withdrawn", now.UTC().Format(time.RFC3339Nano),
		"Offer withdrawn", "The hiring team has withdrawn this offer.", "",
		"Role", offer.JobTitle, offer.CompensationSummary); err != nil {
		return domain.Offer{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE notifications SET voided_at=statement_timestamp()
		WHERE resource_id=$1::uuid AND event_type='offer.response_reminder' AND voided_at IS NULL
		AND email_status<>'sending'`, offerID); err != nil {
		return domain.Offer{}, err
	}
	return offer, tx.Commit(ctx)
}

func expireLockedOffer(ctx context.Context, tx pgx.Tx, offer domain.Offer, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE offers SET status='expired', updated_at=$2 WHERE id=$1::uuid`, offer.ID, now); err != nil {
		return err
	}
	if err := syncOfferApplication(ctx, tx, offer.ApplicationID, "offer_expired", now); err != nil {
		return err
	}
	if err := enqueueOfferNotice(ctx, tx, offer.ID, "offer.expired", "expired",
		"Offer response deadline passed", "The response deadline for this offer has passed.",
		"The candidate did not respond to the offer before the deadline. The application is now marked Offer Expired.",
		"Role", offer.JobTitle, offer.CompensationSummary); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return domain.ErrOfferExpired
}

func enqueueOfferNotice(ctx context.Context, tx pgx.Tx, offerID, eventType, revision, title, candidateBody, companyBody, factLabel, factValue, detail string) error {
	_, err := tx.Exec(ctx, `WITH context AS (
		SELECT o.id,o.application_id,o.job_title,o.compensation_summary,o.response_deadline,
			a.cand_id,c.email AS candidate_email,j.company_id,co.email AS company_email,
			CASE WHEN r.id IS NOT NULL THEN c.name ELSE coalesce(pe.anonymous_identifier::text,md5(a.id::text||':offer')::uuid::text) END AS candidate_label
		FROM offers o JOIN applications a ON a.id=o.application_id JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
		LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
		LEFT JOIN identity_reveal_records r ON r.application_id=a.id AND r.candidate_id=a.cand_id AND r.revealed_by=j.company_id
		WHERE o.id=$1::uuid
	), recipients AS (
		SELECT 'candidate'::text account_type,cand_id account_id,candidate_email email,
			$2||':candidate:'||id::text||':'||$3 action_key,$4::text title,$5::text body,
			'/candidate/offers/'||id::text action_url
		FROM context WHERE $5::text<>''
		UNION ALL
		SELECT 'company',company_id,company_email,$2||':company:'||id::text||':'||$3,$4,$6,
			'/employer/offers/'||id::text FROM context WHERE $6::text<>''
	)
	INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,
		resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
	SELECT account_type,account_id,action_key,$2,title,body,action_url,
		jsonb_build_object('factLabel',$7::text,'factValue',$8::text,'detail',$9::text,'candidateLabel',
			CASE WHEN account_type='company' THEN (SELECT candidate_label FROM context) END),
		$1::uuid,$3,NULLIF(btrim(email),''),title,
		CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
		CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
	FROM recipients ON CONFLICT(event_key) DO NOTHING`, offerID, eventType, revision, title, candidateBody, companyBody, factLabel, factValue, detail)
	return err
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
