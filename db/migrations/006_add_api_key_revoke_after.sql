ALTER TABLE api_keys
ADD COLUMN IF NOT EXISTS revoke_after timestamptz;

CREATE INDEX IF NOT EXISTS api_keys_revoke_after_idx ON api_keys (revoke_after);
