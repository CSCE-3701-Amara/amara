-- name: CompanyRegistrationEmailExists :one
SELECT EXISTS (
    SELECT 1 FROM candidates WHERE lower(email) = lower($1)
    UNION ALL
    SELECT 1 FROM interviewers WHERE lower(email) = lower($1)
    UNION ALL
    SELECT 1 FROM companies WHERE lower(email) = lower($1)
    UNION ALL
    SELECT 1 FROM auth_system_administrators WHERE lower(email) = lower($1)
    UNION ALL
    SELECT 1 FROM auth_company_registration_requests
    WHERE lower(email) = lower($1)
      AND status IN ('pending_review', 'approved')
);

-- name: CompanyRegistrationNumberExists :one
SELECT EXISTS (
    SELECT 1 FROM auth_company_registration_requests
    WHERE lower(registration_number) = lower($1)
      AND status IN ('pending_review', 'approved')
);

-- name: CreateCompanyRegistration :one
WITH request AS (
    INSERT INTO auth_company_registration_requests
        (company_name, registration_number, email, password_hash, salt, status, created_at, reviewed_at, requester_name)
    VALUES ($1, $2, $3, $4, $5, 'pending_review', sqlc.arg(created_at)::timestamp,
            NULL,
            sqlc.narg(requester_name)::text)
    RETURNING id, company_name, email, password_hash, salt, status, created_at
)
    SELECT request.id::text AS id, request.email, request.status, request.created_at
    FROM request;
