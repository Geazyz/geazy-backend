-- OTP-based password reset (6-digit code, 10-minute TTL, max 3 wrong attempts).
-- Replaces the older link-token approach for pre-login forgot-password flow.
-- The link-token table (password_reset_tokens) is kept for backward compat but
-- is no longer used by new flows.

CREATE TABLE IF NOT EXISTS password_reset_otps (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    otp_hash    TEXT        NOT NULL,          -- SHA-256 of the 6-digit OTP
    expires_at  TIMESTAMPTZ NOT NULL,
    attempts    INT         NOT NULL DEFAULT 0, -- wrong-guess counter (max 3)
    used_at     TIMESTAMPTZ,                   -- NULL = still active
    requested_ip TEXT       NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_password_reset_otps_user_id  ON password_reset_otps(user_id);
CREATE INDEX IF NOT EXISTS idx_password_reset_otps_expires  ON password_reset_otps(expires_at);
