-- name: CountCompanyRegistrationReviews :one
SELECT count(*) FROM auth_company_registration_requests
WHERE status = sqlc.arg(status)::text;

-- name: ListCompanyRegistrationReviews :many
SELECT id, company_name, registration_number, requester_name, email, status,
       created_at, reviewed_at, review_reason
FROM auth_company_registration_requests
WHERE status = sqlc.arg(status)::text
ORDER BY created_at ASC, id ASC
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetCompanyRegistrationReview :one
SELECT id, company_name, registration_number, requester_name, email, status,
       created_at, reviewed_at, review_reason
FROM auth_company_registration_requests
WHERE id = sqlc.arg(request_id)::uuid;

-- name: LockCompanyRegistrationReview :one
SELECT id, company_name, registration_number, requester_name, email, status,
       created_at, reviewed_at, review_reason
FROM auth_company_registration_requests
WHERE id = sqlc.arg(request_id)::uuid
FOR UPDATE;

-- name: RecordCompanyRegistrationReview :exec
UPDATE auth_company_registration_requests
SET status = sqlc.arg(status)::text,
    reviewed_at = now() AT TIME ZONE 'UTC',
    review_reason = sqlc.arg(reason)::text
WHERE id = sqlc.arg(request_id)::uuid;

-- name: AddCompanyRegistrationReviewEvent :exec
INSERT INTO auth_company_registration_review_events (request_id, reviewer_id, decision, reason)
VALUES ($1, $2, $3, $4);

-- name: LatestCompanyRegistrationReviewEvent :one
SELECT reviewer_id, decision, reason
FROM auth_company_registration_review_events
WHERE request_id = sqlc.arg(request_id)::uuid
ORDER BY id DESC
LIMIT 1;

-- name: ProvisionApprovedCompany :execrows
INSERT INTO companies (id, legal_name, email, password_hash, salt, approved, created_at)
SELECT r.id, r.company_name, r.email, r.password_hash, r.salt, TRUE, now() AT TIME ZONE 'UTC'
FROM auth_company_registration_requests r
WHERE r.id = sqlc.arg(request_id)::uuid
  AND r.status = 'pending_review'
  AND NOT EXISTS (SELECT 1 FROM candidates WHERE lower(email) = lower(r.email))
  AND NOT EXISTS (SELECT 1 FROM interviewers WHERE lower(email) = lower(r.email))
  AND NOT EXISTS (SELECT 1 FROM companies WHERE lower(email) = lower(r.email))
ON CONFLICT DO NOTHING;

-- name: ClaimCompanyRegistrationReviewEmail :one
WITH next_email AS (
    SELECT e.id
    FROM auth_company_registration_review_events e
    WHERE e.notification_delivered_at IS NULL
      AND e.notification_retry_at <= now()
      AND NOT EXISTS (
          SELECT 1 FROM auth_company_registration_review_events earlier
          WHERE earlier.request_id = e.request_id
            AND earlier.id < e.id
            AND earlier.notification_delivered_at IS NULL
      )
    ORDER BY e.notification_retry_at, e.id
    LIMIT 1
    FOR UPDATE OF e SKIP LOCKED
)
UPDATE auth_company_registration_review_events e
SET notification_attempts = e.notification_attempts + 1,
    notification_retry_at = now() + interval '2 minutes'
FROM next_email, auth_company_registration_requests r
WHERE e.id = next_email.id AND r.id = e.request_id
RETURNING e.id, e.notification_attempts, e.decision, e.reason, r.email;

-- name: CompleteCompanyRegistrationReviewEmail :execrows
UPDATE auth_company_registration_review_events
SET notification_delivered_at = now()
WHERE id = sqlc.arg(event_id)
  AND notification_attempts = sqlc.arg(attempt)
  AND notification_delivered_at IS NULL;

-- name: RetryCompanyRegistrationReviewEmail :execrows
UPDATE auth_company_registration_review_events
SET notification_retry_at = now() + make_interval(mins => sqlc.arg(delay_minutes)::int)
WHERE id = sqlc.arg(event_id)
  AND notification_attempts = sqlc.arg(attempt)
  AND notification_delivered_at IS NULL;
