package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrOfferNotFound            = errors.New("offer not found")
	ErrOfferConflict            = errors.New("offer state changed")
	ErrOfferExpired             = errors.New("offer response deadline has passed")
	ErrOfferCapacityExceeded    = errors.New("posting capacity would be exceeded")
	ErrOfferCapacityUnavailable = errors.New("posting capacity is unavailable")
	ErrOfferInvalid             = errors.New("offer details are invalid")
)

type OfferRepository struct{ pool *pgxpool.Pool }

func NewOfferRepository(pool *pgxpool.Pool) *OfferRepository { return &OfferRepository{pool: pool} }

type OfferCreate struct {
	ApplicationID           string
	CompanyID               string
	CompensationSummary     string
	ProposedStartDate       time.Time
	ResponseDeadline        time.Time
	Message                 string
	ConfirmCapacityExceeded bool
}

type OfferDeadlineExtension struct {
	OfferID          string
	CompanyID        string
	ActorID          string
	ResponseDeadline time.Time
	Reason           string
}

func (r *OfferRepository) List(ctx context.Context, accountType, accountID, companyID, status, applicationID string, limit, offset int) (json.RawMessage, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, listOffersSQL, accountType, accountID, companyID, nullString(status), nullString(applicationID), limit, offset).Scan(&result)
	return result, err
}

func (r *OfferRepository) ListApplication(ctx context.Context, accountType, accountID, companyID, applicationID string, limit, offset int) (json.RawMessage, error) {
	var context struct {
		CandidateLabel    string `json:"candidateLabel"`
		JobTitle          string `json:"jobTitle"`
		ApplicationStatus string `json:"applicationStatus"`
		IdentityRevealed  bool   `json:"identityRevealed"`
	}
	err := r.pool.QueryRow(ctx, `SELECT CASE
			WHEN $2='company' AND coalesce(p.anonymity_enabled,FALSE) AND r.application_id IS NULL
			THEN 'Candidate '||coalesce(pe.anonymous_identifier::text,'pending identity release')
			ELSE coalesce(c.name,'Candidate') END,
		j.title,a.status,CASE WHEN $2<>'company' OR NOT coalesce(p.anonymity_enabled,FALSE) OR r.application_id IS NOT NULL THEN TRUE ELSE FALSE END
		FROM applications a JOIN candidates c ON c.id=a.cand_id JOIN job_postings j ON j.id=a.posting_id
		LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
		LEFT JOIN pipeline_versions pv ON pv.id=pe.pipeline_version_id
		LEFT JOIN pipelines p ON p.id=pv.pipeline_id
		LEFT JOIN identity_reveal_records r ON r.application_id=a.id
		WHERE a.id=$1::uuid AND (($2='candidate' AND a.cand_id=$3::uuid) OR ($2='company' AND j.company_id=$4::uuid))`,
		applicationID, accountType, accountID, companyID).Scan(&context.CandidateLabel, &context.JobTitle, &context.ApplicationStatus, &context.IdentityRevealed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOfferNotFound
		}
		return nil, err
	}
	page, err := r.List(ctx, accountType, accountID, companyID, "", applicationID, limit, offset)
	if err != nil {
		return nil, err
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(page, &result); err != nil {
		return nil, err
	}
	contextJSON, err := json.Marshal(context)
	if err != nil {
		return nil, err
	}
	result["context"] = contextJSON
	return json.Marshal(result)
}

func (r *OfferRepository) Get(ctx context.Context, offerID, accountType, accountID, companyID string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, getOfferSQL, offerID, accountType, accountID, companyID).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	return result, err
}

func (r *OfferRepository) Create(ctx context.Context, offer OfferCreate) (json.RawMessage, error) {
	offer.CompensationSummary = strings.TrimSpace(offer.CompensationSummary)
	offer.Message = strings.TrimSpace(offer.Message)
	if offer.CompensationSummary == "" || len(offer.CompensationSummary) > 2000 || len(offer.Message) > 5000 ||
		offer.ResponseDeadline.IsZero() || offer.ProposedStartDate.IsZero() {
		return nil, ErrOfferInvalid
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var candidateID, candidateEmail, candidateName, jobTitle string
	var capacity *int32
	if err := tx.QueryRow(ctx, `SELECT a.cand_id::text,c.email,c.name,j.title,j.open_positions
		FROM applications a JOIN candidates c ON c.id=a.cand_id JOIN job_postings j ON j.id=a.posting_id
		WHERE a.id=$1::uuid AND j.company_id=$2::uuid AND a.status='finalist' AND j.deleted_at IS NULL
		FOR UPDATE OF a,j`, offer.ApplicationID, offer.CompanyID).Scan(&candidateID, &candidateEmail, &candidateName, &jobTitle, &capacity); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOfferNotFound
		}
		return nil, err
	}
	if capacity == nil || *capacity < 1 {
		return nil, ErrOfferCapacityUnavailable
	}
	var used int32
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM offers o JOIN applications a ON a.id=o.application_id
		WHERE a.posting_id=(SELECT posting_id FROM applications WHERE id=$1::uuid) AND o.status IN ('pending','accepted')`,
		offer.ApplicationID).Scan(&used); err != nil {
		return nil, ErrOfferCapacityUnavailable
	}
	overCapacity := used+1 > *capacity
	if overCapacity && !offer.ConfirmCapacityExceeded {
		return nil, ErrOfferCapacityExceeded
	}
	var offerID string
	err = tx.QueryRow(ctx, `INSERT INTO offers(id,application_id,job_title,compensation_summary,proposed_start_date,response_deadline,message,capacity_confirmed_at)
		SELECT gen_random_uuid(),$1::uuid,$2,$3,$4::date,$5,$6,CASE WHEN $7 THEN statement_timestamp() END
		WHERE $5::timestamptz>clock_timestamp()
		RETURNING id::text`, offer.ApplicationID, jobTitle, offer.CompensationSummary, offer.ProposedStartDate.Format("2006-01-02"), offer.ResponseDeadline, nullString(offer.Message), overCapacity).Scan(&offerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferInvalid
	}
	if err != nil {
		return nil, mapOfferWriteError(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET status='offer_pending',updated_at=statement_timestamp() WHERE id=$1::uuid`, offer.ApplicationID); err != nil {
		return nil, err
	}
	metadata, _ := json.Marshal(map[string]string{"factLabel": "Respond by", "factValue": formatDeadline(offer.ResponseDeadline), "detail": offer.CompensationSummary})
	if err := enqueueOfferNotification(ctx, tx, offerID, "candidate", candidateID, candidateEmail,
		"offer.created:candidate:"+offerID, "offer.created", "A job offer is ready for your review",
		"The hiring team has made an offer for "+jobTitle+". Review the details and respond before the deadline.",
		"/candidate/offers/"+offerID, string(metadata), "Offer from AMARA"); err != nil {
		return nil, err
	}
	result, err := getOfferJSON(ctx, tx, offerID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *OfferRepository) Respond(ctx context.Context, offerID, candidateID, response string) (json.RawMessage, error) {
	if response != "accepted" && response != "declined" {
		return nil, ErrOfferInvalid
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var applicationID, companyID, companyEmail, jobTitle, compensation string
	var candidate, candidateEmail, status, oldResponse string
	var deadline time.Time
	err = tx.QueryRow(ctx, `SELECT o.application_id::text,j.company_id::text,co.email,o.job_title,o.compensation_summary,
		a.cand_id::text,c.email,o.status,coalesce(o.response,''),o.response_deadline
		FROM offers o JOIN applications a ON a.id=o.application_id JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
		WHERE o.id=$1::uuid AND a.cand_id=$2::uuid FOR UPDATE OF o,a`, offerID, candidateID).
		Scan(&applicationID, &companyID, &companyEmail, &jobTitle, &compensation, &candidate, &candidateEmail, &status, &oldResponse, &deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	if err != nil {
		return nil, err
	}
	databaseNow, err := readDatabaseClock(ctx, tx)
	if err != nil {
		return nil, err
	}
	if status == response && oldResponse == response {
		result, err := getOfferJSON(ctx, tx, offerID)
		if err != nil {
			return nil, err
		}
		return result, nil
	}
	if status != "pending" {
		return nil, ErrOfferConflict
	}
	if !deadline.After(databaseNow) {
		if err := expireOfferInTx(ctx, tx, offerID, applicationID, candidate, candidateEmail, companyID, companyEmail, jobTitle, compensation); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, ErrOfferExpired
	}
	if _, err := tx.Exec(ctx, `UPDATE offers SET status=$2,response=$2,responded_at=statement_timestamp(),updated_at=statement_timestamp() WHERE id=$1::uuid`, offerID, response); err != nil {
		return nil, err
	}
	applicationStatus := "offer_declined"
	if response == "accepted" {
		applicationStatus = "offer_accepted"
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET status=$2,updated_at=statement_timestamp() WHERE id=$1::uuid`, applicationID, applicationStatus); err != nil {
		return nil, err
	}
	metadata, _ := json.Marshal(map[string]string{"factLabel": "Candidate response", "factValue": strings.Title(response), "detail": jobTitle + " · " + compensation})
	if err := enqueueOfferNotification(ctx, tx, offerID, "company", companyID, companyEmail,
		"offer.response:company:"+offerID, "offer.response", "Candidate "+response+" the offer",
		"The candidate has "+response+" the offer for "+jobTitle+".", "/employer/offers/"+offerID, string(metadata), "Candidate responded to an offer"); err != nil {
		return nil, err
	}
	result, err := getOfferJSON(ctx, tx, offerID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *OfferRepository) Extend(ctx context.Context, extension OfferDeadlineExtension) (json.RawMessage, error) {
	extension.Reason = strings.TrimSpace(extension.Reason)
	if extension.ResponseDeadline.IsZero() || extension.Reason == "" || len(extension.Reason) > 2000 {
		return nil, ErrOfferInvalid
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var applicationID, candidateID, candidateEmail, companyID, companyEmail, jobTitle, compensation, status string
	var oldDeadline time.Time
	err = tx.QueryRow(ctx, `SELECT o.application_id::text,a.cand_id::text,c.email,j.company_id::text,co.email,o.job_title,o.compensation_summary,o.status,o.response_deadline
		FROM offers o JOIN applications a ON a.id=o.application_id JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
		WHERE o.id=$1::uuid AND j.company_id=$2::uuid FOR UPDATE OF o,a`, extension.OfferID, extension.CompanyID).
		Scan(&applicationID, &candidateID, &candidateEmail, &companyID, &companyEmail, &jobTitle, &compensation, &status, &oldDeadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	if err != nil {
		return nil, err
	}
	databaseNow, err := readDatabaseClock(ctx, tx)
	if err != nil {
		return nil, err
	}
	if status != "pending" {
		return nil, ErrOfferConflict
	}
	if !oldDeadline.After(databaseNow) {
		if err := expireOfferInTx(ctx, tx, extension.OfferID, applicationID, candidateID, candidateEmail, companyID, companyEmail, jobTitle, compensation); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, ErrOfferExpired
	}
	if !extension.ResponseDeadline.After(oldDeadline) {
		return nil, ErrOfferInvalid
	}
	_, err = tx.Exec(ctx, `UPDATE offers SET deadline_history=deadline_history||jsonb_build_array(jsonb_build_object(
		'oldDeadline',response_deadline,'newDeadline',$2::timestamptz,'actorId',$3::uuid,'changedAt',statement_timestamp(),'reason',$4)),
		response_deadline=$2,updated_at=statement_timestamp() WHERE id=$1::uuid`, extension.OfferID, extension.ResponseDeadline, extension.ActorID, extension.Reason)
	if err != nil {
		return nil, err
	}
	metadata, _ := json.Marshal(map[string]string{"factLabel": "New response deadline", "factValue": formatDeadline(extension.ResponseDeadline), "detail": extension.Reason})
	if err := enqueueOfferNotification(ctx, tx, extension.OfferID, "candidate", candidateID, candidateEmail,
		"offer.deadline_extended:candidate:"+extension.OfferID+":"+extension.ResponseDeadline.UTC().Format(time.RFC3339Nano),
		"offer.deadline_extended", "Your offer response deadline has changed",
		"The hiring team has extended the response deadline for "+jobTitle+".", "/candidate/offers/"+extension.OfferID, string(metadata), "Offer response deadline extended"); err != nil {
		return nil, err
	}
	result, err := getOfferJSON(ctx, tx, extension.OfferID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *OfferRepository) Withdraw(ctx context.Context, offerID, companyID string) (json.RawMessage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var applicationID, candidateID, candidateEmail, companyEmail, jobTitle, compensation, status string
	var deadline time.Time
	err = tx.QueryRow(ctx, `SELECT o.application_id::text,a.cand_id::text,c.email,co.email,o.job_title,o.compensation_summary,o.status,o.response_deadline
		FROM offers o JOIN applications a ON a.id=o.application_id JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
		WHERE o.id=$1::uuid AND j.company_id=$2::uuid FOR UPDATE OF o,a`, offerID, companyID).
		Scan(&applicationID, &candidateID, &candidateEmail, &companyEmail, &jobTitle, &compensation, &status, &deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOfferNotFound
	}
	if err != nil {
		return nil, err
	}
	databaseNow, err := readDatabaseClock(ctx, tx)
	if err != nil {
		return nil, err
	}
	if status == "withdrawn" {
		return getOfferJSON(ctx, tx, offerID)
	}
	if status != "pending" {
		return nil, ErrOfferConflict
	}
	if !deadline.After(databaseNow) {
		if err := expireOfferInTx(ctx, tx, offerID, applicationID, candidateID, candidateEmail, companyID, companyEmail, jobTitle, compensation); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, ErrOfferExpired
	}
	if _, err := tx.Exec(ctx, `UPDATE offers SET status='withdrawn',withdrawn_at=statement_timestamp(),updated_at=statement_timestamp() WHERE id=$1::uuid`, offerID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET status='finalist',updated_at=statement_timestamp() WHERE id=$1::uuid`, applicationID); err != nil {
		return nil, err
	}
	metadata, _ := json.Marshal(map[string]string{"factLabel": "Role", "factValue": jobTitle, "detail": "The offer is no longer active."})
	if err := enqueueOfferNotification(ctx, tx, offerID, "candidate", candidateID, candidateEmail,
		"offer.withdrawn:candidate:"+offerID, "offer.withdrawn", "The hiring team withdrew the offer",
		"The offer for "+jobTitle+" has been withdrawn by the hiring team.", "/candidate/offers/"+offerID, string(metadata), "Offer withdrawn"); err != nil {
		return nil, err
	}
	result, err := getOfferJSON(ctx, tx, offerID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func expireOfferInTx(ctx context.Context, tx pgx.Tx, offerID, applicationID, candidateID, candidateEmail, companyID, companyEmail, jobTitle, compensation string) error {
	if _, err := tx.Exec(ctx, `UPDATE offers SET status='expired',updated_at=statement_timestamp() WHERE id=$1::uuid AND status='pending'`, offerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET status='offer_expired',updated_at=statement_timestamp() WHERE id=$1::uuid AND status='offer_pending'`, applicationID); err != nil {
		return err
	}
	metadata, _ := json.Marshal(map[string]string{"factLabel": "Role", "factValue": jobTitle, "detail": compensation})
	for _, recipient := range []struct{ kind, id, address, suffix, path string }{
		{"candidate", candidateID, candidateEmail, "candidate", "/candidate/offers/" + offerID},
		{"company", companyID, companyEmail, "company", "/employer/offers/" + offerID},
	} {
		if err := enqueueOfferNotification(ctx, tx, offerID, recipient.kind, recipient.id, recipient.address,
			"offer.expired:"+recipient.suffix+":"+offerID, "offer.expired", "Offer response deadline passed",
			"The response deadline for the offer for "+jobTitle+" has passed.", recipient.path, string(metadata), "Offer response deadline passed"); err != nil {
			return err
		}
	}
	return nil
}

func enqueueOfferNotification(ctx context.Context, tx pgx.Tx, offerID, accountType, accountID, recipient, eventKey, eventType, title, body, actionURL, metadata, subject string) error {
	_, err := tx.Exec(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
		VALUES($1,$2::uuid,$3,$4,$5,$6,$7,$8::jsonb,$9::uuid,$10,NULLIF(btrim($11),''),$12,
		CASE WHEN $11 IS NULL OR btrim($11)='' THEN 'skipped' ELSE 'pending' END,
		CASE WHEN $11 IS NULL OR btrim($11)='' THEN NULL ELSE statement_timestamp() END)
		ON CONFLICT(event_key) DO NOTHING`, accountType, accountID, eventKey, eventType, title, body, actionURL, metadata, offerID, eventKey, recipient, subject)
	return err
}

func formatDeadline(value time.Time) string {
	return value.UTC().Format("Mon, 02 Jan 2006 03:04 PM UTC")
}

func readDatabaseClock(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now, err
}

func nullString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func mapOfferWriteError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "offers_one_pending_application_idx") || strings.Contains(err.Error(), "offers_one_pending_candidate_posting_idx") {
		return ErrOfferConflict
	}
	return err
}

type offerQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func getOfferJSON(ctx context.Context, q offerQuery, offerID string) (json.RawMessage, error) {
	var result json.RawMessage
	err := q.QueryRow(ctx, `SELECT `+offerProjection+` FROM offers o
		JOIN applications a ON a.id=o.application_id JOIN job_postings j ON j.id=a.posting_id
		JOIN candidates c ON c.id=a.cand_id
		LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
		LEFT JOIN pipeline_versions pv ON pv.id=pe.pipeline_version_id
		LEFT JOIN pipelines p ON p.id=pv.pipeline_id
		LEFT JOIN identity_reveal_records r ON r.application_id=a.id
		WHERE o.id=$1::uuid`, offerID).Scan(&result)
	return result, err
}

const offerProjection = `jsonb_build_object(
	'id',o.id,'applicationId',o.application_id,'jobTitle',o.job_title,'compensationSummary',o.compensation_summary,
	'candidateLabel',CASE WHEN coalesce(p.anonymity_enabled,FALSE) AND r.application_id IS NULL
		THEN 'Candidate '||coalesce(pe.anonymous_identifier::text,'pending identity release') ELSE coalesce(c.name,'Candidate') END,
	'proposedStartDate',o.proposed_start_date,'responseDeadline',o.response_deadline,'message',o.message,'status',o.status,
	'response',o.response,'respondedAt',o.responded_at,'withdrawnAt',o.withdrawn_at,'createdAt',o.created_at,
	'updatedAt',o.updated_at,'deadlineHistory',o.deadline_history)`

const getOfferSQL = `SELECT ` + offerProjection + ` FROM offers o
JOIN applications a ON a.id=o.application_id JOIN job_postings j ON j.id=a.posting_id
JOIN candidates c ON c.id=a.cand_id
LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
LEFT JOIN pipeline_versions pv ON pv.id=pe.pipeline_version_id
LEFT JOIN pipelines p ON p.id=pv.pipeline_id
LEFT JOIN identity_reveal_records r ON r.application_id=a.id
WHERE o.id=$1::uuid AND (($2='candidate' AND a.cand_id=$3::uuid) OR ($2='company' AND j.company_id=$4::uuid))`

const listOffersSQL = `WITH accessible AS (
	SELECT o.*,
	 CASE WHEN coalesce(p.anonymity_enabled,FALSE) AND r.application_id IS NULL
	  THEN 'Candidate '||coalesce(pe.anonymous_identifier::text,'pending identity release') ELSE coalesce(c.name,'Candidate') END AS candidate_label
	 FROM offers o JOIN applications a ON a.id=o.application_id JOIN job_postings j ON j.id=a.posting_id
	 JOIN candidates c ON c.id=a.cand_id
	 LEFT JOIN pipeline_executions pe ON pe.application_id=a.id
	 LEFT JOIN pipeline_versions pv ON pv.id=pe.pipeline_version_id
	 LEFT JOIN pipelines p ON p.id=pv.pipeline_id
	 LEFT JOIN identity_reveal_records r ON r.application_id=a.id
	WHERE (($1='candidate' AND a.cand_id=$2::uuid) OR ($1='company' AND j.company_id=$3::uuid))
	AND ($4::text IS NULL OR o.status=$4) AND ($5::uuid IS NULL OR o.application_id=$5::uuid)
), page AS (
	SELECT * FROM accessible ORDER BY created_at DESC,id DESC LIMIT $6 OFFSET $7
), all_rows AS (
	SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'applicationId',application_id,'jobTitle',job_title,'candidateLabel',candidate_label,
	'compensationSummary',compensation_summary,'proposedStartDate',proposed_start_date,'responseDeadline',response_deadline,
	'message',message,'status',status,'response',response,'respondedAt',responded_at,'withdrawnAt',withdrawn_at,
	'createdAt',created_at,'updatedAt',updated_at,'deadlineHistory',deadline_history) ORDER BY created_at DESC,id DESC),'[]'::jsonb) data
	FROM page
)
SELECT jsonb_build_object('data',all_rows.data,'pagination',jsonb_build_object('limit',$6,'offset',$7,'total',(SELECT count(*) FROM accessible)))
FROM all_rows`
