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

func (r *SupportingDocumentRepository) CreateSupportingDocument(ctx context.Context, accountID string, accountType domain.AccountType, filename, mediaType string, content []byte) (domain.SupportingDocument, error) {
	owner, err := parseUUID(accountID)
	if err != nil || !validDocumentOwnerType(accountType) {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	if len(content) == 0 || len(content) > domain.MaxSupportingDocumentBytes {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	checksum := sha256.Sum256(content)
	var document domain.SupportingDocument
	var uploadedAt pgtype.Timestamptz
	err = r.pool.QueryRow(ctx, `INSERT INTO auth_supporting_documents
		(account_id,account_type,filename,media_type,size_bytes,checksum_sha256,content)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id::text,filename,media_type,size_bytes,uploaded_at`, owner, string(accountType), filename,
		mediaType, len(content), checksum[:], content).Scan(&document.ID, &document.Filename,
		&document.MediaType, &document.SizeBytes, &uploadedAt)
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
	rows, err := r.pool.Query(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at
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
		if err := rows.Scan(&document.ID, &document.Filename, &document.MediaType, &document.SizeBytes, &uploadedAt); err != nil {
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
	err = r.pool.QueryRow(ctx, `SELECT id::text,filename,media_type,size_bytes,uploaded_at,content
		FROM auth_supporting_documents WHERE id=$1 AND account_id=$2 AND account_type=$3`, id, owner, string(accountType)).
		Scan(&document.ID, &document.Filename, &document.MediaType, &document.SizeBytes, &uploadedAt, &document.Content)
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
