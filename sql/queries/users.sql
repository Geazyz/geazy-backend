-- name: CreateUser :one
INSERT INTO users (email, password_hash, display_name, role)
VALUES ($1, $2, $3, $4)
RETURNING id, email, password_hash, display_name, role, email_verified, avatar_url, last_login_at, created_at, updated_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, display_name, role, email_verified, avatar_url, last_login_at, created_at, updated_at
FROM users
WHERE lower(email) = lower($1);

-- name: GetUserByID :one
SELECT id, email, password_hash, display_name, role, email_verified, avatar_url, last_login_at, created_at, updated_at
FROM users
WHERE id = $1;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $2, updated_at = now()
WHERE id = $1;

-- name: MarkUserEmailVerified :exec
UPDATE users
SET email_verified = true, updated_at = now()
WHERE id = $1;

-- name: UpdateUserLastLogin :exec
UPDATE users
SET last_login_at = now(), updated_at = now()
WHERE id = $1;

-- name: UpdateUserOAuthProfile :exec
UPDATE users
SET display_name = CASE WHEN display_name = '' THEN $2 ELSE display_name END,
    avatar_url = CASE WHEN avatar_url = '' THEN $3 ELSE avatar_url END,
    email_verified = email_verified OR $4,
    updated_at = now()
WHERE id = $1;
