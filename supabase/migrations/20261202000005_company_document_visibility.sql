-- +goose Up
ALTER TABLE auth_supporting_documents
 ADD COLUMN visibility TEXT NOT NULL DEFAULT 'company_only',
 ADD CONSTRAINT supporting_document_visibility CHECK (
   visibility IN ('company_only', 'company_and_interviewers', 'public')
   AND (account_type = 'company' OR visibility = 'company_only')
 );
