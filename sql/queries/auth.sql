-- name: CreateOAuthAccount :one
INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email, email_verified)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, provider, provider_user_id, email, email_verified, created_at, updated_at;

-- name: GetOAuthAccountByProvider :one
SELECT id, user_id, provider, provider_user_id, email, email_verified, created_at, updated_at
FROM oauth_accounts
WHERE provider = $1 AND provider_user_id = $2;

-- name: GetOAuthAccountByUser :one
SELECT id, user_id, provider, provider_user_id, email, email_verified, created_at, updated_at
FROM oauth_accounts
WHERE user_id = $1 AND provider = $2;

-- name: UpdateOAuthAccountEmail :exec
UPDATE oauth_accounts
SET email = $3, email_verified = $4, updated_at = now()
WHERE provider = $1 AND provider_user_id = $2;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at, user_agent, ip)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, token_hash, family_id, expires_at, revoked_at, replaced_by, user_agent, ip, created_at;

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, token_hash, family_id, expires_at, revoked_at, replaced_by, user_agent, ip, created_at
FROM refresh_tokens
WHERE token_hash = $1;

-- name: RevokeRefreshTokenIfActive :one
UPDATE refresh_tokens
SET revoked_at = now()
WHERE id = $1 AND revoked_at IS NULL
RETURNING id, user_id, family_id;

-- name: SetRefreshTokenReplacement :exec
UPDATE refresh_tokens
SET replaced_by = $2
WHERE id = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, now())
WHERE family_id = $1;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, now())
WHERE user_id = $1;

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM refresh_tokens
WHERE expires_at < now() - interval '30 days';

-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (user_id, token_hash, expires_at, requested_ip)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, token_hash, expires_at, used_at, requested_ip, created_at;

-- name: GetPasswordResetTokenByHash :one
SELECT prt.id, prt.user_id, prt.token_hash, prt.expires_at, prt.used_at, prt.requested_ip, prt.created_at,
       u.email, u.display_name
FROM password_reset_tokens prt
JOIN users u ON u.id = prt.user_id
WHERE prt.token_hash = $1;

-- name: UsePasswordResetToken :one
UPDATE password_reset_tokens
SET used_at = now()
WHERE id = $1 AND used_at IS NULL AND expires_at > now()
RETURNING id, user_id;

-- name: InvalidateUserPasswordResetTokens :exec
UPDATE password_reset_tokens
SET used_at = COALESCE(used_at, now())
WHERE user_id = $1 AND used_at IS NULL;
