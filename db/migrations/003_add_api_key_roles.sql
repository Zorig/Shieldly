ALTER TABLE api_keys
ADD COLUMN role text NOT NULL DEFAULT 'admin';

ALTER TABLE api_keys
ADD CONSTRAINT api_keys_role_chk CHECK (role IN ('admin', 'reader'));
