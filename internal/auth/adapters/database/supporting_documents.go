package database

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type SupportingDocumentRepository struct{ pool *pgxpool.Pool }

func NewSupportingDocumentRepository(pool *pgxpool.Pool) *SupportingDocumentRepository {
	return &SupportingDocumentRepository{pool: pool}
}

func validDocumentOwnerType(accountType domain.AccountType) bool {
	return accountType == domain.AccountTypeCandidate || accountType == domain.AccountTypeCompany || accountType == domain.AccountTypeInterviewer
}

func (r *SupportingDocumentRepository) CreateSupportingDocument(ctx context.Context, accountID string, accountType domain.AccountType, filename, mediaType string, content []byte, visibility string) (domain.SupportingDocument, error) {
	if accountType == domain.AccountTypeCandidate {
		visibility = domain.DocumentPublic
	}
	owner, err := parseUUID(accountID)
	if err != nil || !validDocumentOwnerType(accountType) {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	if !domain.ValidDocumentVisibility(accountType, visibility) || len(content) == 0 || len(content) > domain.MaxSupportingDocumentBytes {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	checksum := sha256.Sum256(content)
	var document domain.SupportingDocument
	var uploadedAt pgtype.Timestamptz
	err = r.pool.QueryRow(ctx, `INSERT INTO auth_supporting_documents
		(account_id,account_type,filename,media_type,size_bytes,checksum_sha256,content,visibility)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id::text,filename,media_type,size_bytes,uploaded_at,visibility`, owner, string(accountType), filename,
		mediaType, len(content), checksum[:], content, visibility).Scan(&document.ID, &document.Filename,
		&document.MediaType, &document.SizeBytes, &uploadedAt, &document.Visibility)
	if err != nil {
		return domain.SupportingDocument{}, fmt.Errorf("store supporting document: %w", err)
	}
	document.UploadedAt = uploadedAt.Time.UTC()
	return document, nil
}

func (r *SupportingDocumentRepository) ListSupportingDocuments(ctx context.Context, accountID string, accountType domain.AccountType) ([]domain.SupportingDocument, error) {
	owner, err := parseUUID(accountID)
	if err != nil || !validDocumentOwnerType(accountType) {
		return nil, domain.ErrInvalidSupportingDocument
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at,visibility
		FROM auth_supporting_documents WHERE account_id=$1 AND account_type=$2
		ORDER BY uploaded_at DESC,id`, owner, string(accountType))
	if err != nil {
		return nil, fmt.Errorf("list supporting documents: %w", err)
	}
	defer rows.Close()
	documents := make([]domain.SupportingDocument, 0)
	for rows.Next() {
		var document domain.SupportingDocument
		var uploadedAt pgtype.Timestamptz
		if err := rows.Scan(&document.ID, &document.Filename, &document.MediaType, &document.SizeBytes, &uploadedAt, &document.Visibility); err != nil {
			return nil, fmt.Errorf("scan supporting document: %w", err)
		}
		document.UploadedAt = uploadedAt.Time.UTC()
		documents = append(documents, document)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read supporting documents: %w", err)
	}
	return documents, nil
}

func (r *SupportingDocumentRepository) GetSupportingDocument(ctx context.Context, accountID string, accountType domain.AccountType, documentID string) (domain.SupportingDocumentContent, error) {
	owner, err := parseUUID(accountID)
	if err != nil || !validDocumentOwnerType(accountType) {
		return domain.SupportingDocumentContent{}, domain.ErrSupportingDocumentNotFound
	}
	id, err := parseUUID(documentID)
	if err != nil {
		return domain.SupportingDocumentContent{}, domain.ErrSupportingDocumentNotFound
	}
	var document domain.SupportingDocumentContent
	var uploadedAt pgtype.Timestamptz
	err = r.pool.QueryRow(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at,visibility,content
		FROM auth_supporting_documents WHERE id=$1 AND account_id=$2 AND account_type=$3`, id, owner, string(accountType)).
		Scan(&document.ID, &document.Filename, &document.MediaType, &document.SizeBytes, &uploadedAt, &document.Visibility, &document.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SupportingDocumentContent{}, domain.ErrSupportingDocumentNotFound
	}
	if err != nil {
		return domain.SupportingDocumentContent{}, fmt.Errorf("read supporting document: %w", err)
	}
	document.UploadedAt = uploadedAt.Time.UTC()
	return document, nil
}

func (r *SupportingDocumentRepository) DeleteSupportingDocument(ctx context.Context, accountID string, accountType domain.AccountType, documentID string) error {
	owner, err := parseUUID(accountID)
	if err != nil || !validDocumentOwnerType(accountType) {
		return domain.ErrSupportingDocumentNotFound
	}
	id, err := parseUUID(documentID)
	if err != nil {
		return domain.ErrSupportingDocumentNotFound
	}
	result, err := r.pool.Exec(ctx, `DELETE FROM auth_supporting_documents WHERE id=$1 AND account_id=$2 AND account_type=$3`, id, owner, string(accountType))
	if err != nil {
		return fmt.Errorf("delete supporting document: %w", err)
	}
	if result.RowsAffected() == 0 {
		return domain.ErrSupportingDocumentNotFound
	}
	return nil
}

// Company documents are visible to their owner, everyone for public files, and
// active interviewers belonging to the owning company for team files.
const companyDocumentAccess = `account_type='company' AND account_id=$1::uuid AND (
 (visibility='public' AND EXISTS(SELECT 1 FROM companies c WHERE c.id=account_id AND c.approved AND c.deleted_at IS NULL AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned,FALSE)))
 OR ($3='company' AND account_id::text=$2)
 OR (visibility='company_and_interviewers' AND $3='interviewer' AND EXISTS (
 SELECT 1 FROM interviewers i WHERE i.id::text=$2 AND i.company_id=account_id AND i.account_status='active' AND i.deleted_at IS NULL AND i.deactivated_at IS NULL AND NOT COALESCE(i.banned,FALSE))))`

func (r *SupportingDocumentRepository) UpdateSupportingDocumentVisibility(ctx context.Context, accountID, documentID, visibility string) (domain.SupportingDocument, error) {
	var d domain.SupportingDocument
	err := r.pool.QueryRow(ctx, `UPDATE auth_supporting_documents SET visibility=$3
 WHERE account_id::text=$1 AND id::text=$2 AND account_type='company'
 RETURNING id::text,filename,media_type,size_bytes,uploaded_at,visibility`, accountID, documentID, visibility).
		Scan(&d.ID, &d.Filename, &d.MediaType, &d.SizeBytes, &d.UploadedAt, &d.Visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrSupportingDocumentNotFound
	}
	return d, err
}

func (r *SupportingDocumentRepository) ListCompanyDocuments(ctx context.Context, companyID, viewerID string, viewerType domain.AccountType) ([]domain.SupportingDocument, error) {
	if _, err := parseUUID(companyID); err != nil {
		return nil, domain.ErrSupportingDocumentNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at,visibility FROM auth_supporting_documents WHERE `+companyDocumentAccess+` ORDER BY uploaded_at DESC,id`, companyID, viewerID, string(viewerType))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	documents := make([]domain.SupportingDocument, 0)
	for rows.Next() {
		var d domain.SupportingDocument
		if err := rows.Scan(&d.ID, &d.Filename, &d.MediaType, &d.SizeBytes, &d.UploadedAt, &d.Visibility); err != nil {
			return nil, err
		}
		documents = append(documents, d)
	}
	return documents, rows.Err()
}

func (r *SupportingDocumentRepository) GetCompanyDocument(ctx context.Context, companyID, documentID, viewerID string, viewerType domain.AccountType) (domain.SupportingDocumentContent, error) {
	var d domain.SupportingDocumentContent
	if _, err := parseUUID(companyID); err != nil {
		return d, domain.ErrSupportingDocumentNotFound
	}
	err := r.pool.QueryRow(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at,visibility,content FROM auth_supporting_documents WHERE `+companyDocumentAccess+` AND id::text=$4`, companyID, viewerID, string(viewerType), documentID).
		Scan(&d.ID, &d.Filename, &d.MediaType, &d.SizeBytes, &d.UploadedAt, &d.Visibility, &d.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrSupportingDocumentNotFound
	}
	return d, err
}

// Candidate documents are public while the owning account is active. A share
// token can locate the same files without exposing the account ID in a profile.
const candidateDocumentAccess = `d.account_type='candidate' AND d.visibility='public'
 AND EXISTS (SELECT 1 FROM candidates c WHERE c.id=d.account_id
 AND (($1<>'' AND c.id::text=$1) OR ($2<>'' AND c.profile_share_token::text=$2))
 AND c.account_status='active' AND c.deleted_at IS NULL AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned,FALSE))`

func validCandidateDocumentLookup(candidateID, shareToken string) bool {
	if candidateID != "" {
		_, err := parseUUID(candidateID)
		return err == nil && shareToken == ""
	}
	_, err := parseUUID(shareToken)
	return err == nil
}

func (r *SupportingDocumentRepository) ListCandidateDocuments(ctx context.Context, candidateID, shareToken string) ([]domain.SupportingDocument, error) {
	if !validCandidateDocumentLookup(candidateID, shareToken) {
		return nil, domain.ErrSupportingDocumentNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT d.id::text,d.filename,d.media_type,d.size_bytes,d.uploaded_at,d.visibility
 FROM auth_supporting_documents d WHERE `+candidateDocumentAccess+` ORDER BY d.uploaded_at DESC,d.id`, candidateID, shareToken)
	if err != nil {
		return nil, fmt.Errorf("list candidate documents: %w", err)
	}
	defer rows.Close()
	documents := make([]domain.SupportingDocument, 0)
	for rows.Next() {
		var d domain.SupportingDocument
		if err := rows.Scan(&d.ID, &d.Filename, &d.MediaType, &d.SizeBytes, &d.UploadedAt, &d.Visibility); err != nil {
			return nil, err
		}
		documents = append(documents, d)
	}
	return documents, rows.Err()
}

func (r *SupportingDocumentRepository) GetCandidateDocument(ctx context.Context, candidateID, shareToken, documentID string) (domain.SupportingDocumentContent, error) {
	var d domain.SupportingDocumentContent
	if !validCandidateDocumentLookup(candidateID, shareToken) {
		return d, domain.ErrSupportingDocumentNotFound
	}
	err := r.pool.QueryRow(ctx, `SELECT d.id::text,d.filename,d.media_type,d.size_bytes,d.uploaded_at,d.visibility,d.content
 FROM auth_supporting_documents d WHERE `+candidateDocumentAccess+` AND d.id::text=$3`, candidateID, shareToken, documentID).
		Scan(&d.ID, &d.Filename, &d.MediaType, &d.SizeBytes, &d.UploadedAt, &d.Visibility, &d.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrSupportingDocumentNotFound
	}
	return d, err
}
