-- name: CreatePasswordOTP :one
INSERT INTO password_reset_otps (user_id, otp_hash, expires_at, requested_ip)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, otp_hash, expires_at, attempts, used_at, requested_ip, created_at;

-- name: GetActiveOTPByUser :one
-- Fetch the most recent, unused, unexpired OTP for a user.
SELECT id, user_id, otp_hash, expires_at, attempts, used_at, requested_ip, created_at
FROM password_reset_otps
WHERE user_id = $1
  AND used_at IS NULL
  AND expires_at > now()
ORDER BY created_at DESC
LIMIT 1;

-- name: IncrementOTPAttempts :one
UPDATE password_reset_otps
SET attempts = attempts + 1
WHERE id = $1
RETURNING id, attempts;

-- name: UseOTP :exec
UPDATE password_reset_otps
SET used_at = now()
WHERE id = $1 AND used_at IS NULL;

-- name: InvalidateUserOTPs :exec
UPDATE password_reset_otps
SET used_at = COALESCE(used_at, now())
WHERE user_id = $1 AND used_at IS NULL;
