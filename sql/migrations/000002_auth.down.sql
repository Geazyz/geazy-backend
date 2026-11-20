DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS oauth_accounts;

DROP INDEX IF EXISTS users_email_lower_key;
ALTER TABLE users ADD CONSTRAINT users_email_key UNIQUE (email);

ALTER TABLE users DROP COLUMN IF EXISTS last_login_at;
ALTER TABLE users DROP COLUMN IF EXISTS avatar_url;
ALTER TABLE users DROP COLUMN IF EXISTS email_verified;
ALTER TABLE users ALTER COLUMN password_hash DROP DEFAULT;

-- Note: lower-casing existing emails is not reversed because the original
-- casing is not retained.
