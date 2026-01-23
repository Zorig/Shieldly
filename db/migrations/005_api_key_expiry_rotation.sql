ALTER TABLE api_keys
ADD COLUMN expires_at timestamptz,
ADD COLUMN revoked_at timestamptz,
ADD COLUMN rotated_from uuid,
ADD COLUMN revoke_after timestamptz;

ALTER TABLE api_keys
ADD CONSTRAINT api_keys_rotated_from_fk
FOREIGN KEY (rotated_from)
REFERENCES api_keys(id) ON DELETE SET NULL;

CREATE INDEX api_keys_expires_at_idx ON api_keys (expires_at);
CREATE INDEX api_keys_revoked_at_idx ON api_keys (revoked_at);
CREATE INDEX api_keys_revoke_after_idx ON api_keys (revoke_after);
