-- name: SetCompanyInterviewerCode :execrows
UPDATE companies
SET registration_secret_hash = $2
WHERE id = $1::uuid
  AND approved = TRUE
  AND COALESCE(banned, FALSE) = FALSE
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;
