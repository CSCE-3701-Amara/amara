-- name: CreateCandidateProfileShare :one
UPDATE candidates
SET profile_share_token = COALESCE(profile_share_token, gen_random_uuid())
WHERE id = @id::uuid
  AND account_status = 'active'
  AND COALESCE(banned, FALSE) = FALSE
  AND deleted_at IS NULL
  AND deactivated_at IS NULL
RETURNING profile_share_token::text AS token;

-- name: StopCandidateProfileSharing :execrows
UPDATE candidates
SET profile_share_token = NULL
WHERE id = @id::uuid
  AND account_status = 'active'
  AND COALESCE(banned, FALSE) = FALSE
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;

-- name: GetSharedCandidateProfile :one
SELECT name, biography, years_of_experience, github_profile, linkedin_profile, portfolio_link
FROM candidates
WHERE profile_share_token = @token::uuid
  AND account_status = 'active'
  AND COALESCE(banned, FALSE) = FALSE
  AND deleted_at IS NULL
  AND deactivated_at IS NULL;
