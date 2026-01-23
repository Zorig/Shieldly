ALTER TABLE policies
ADD COLUMN current_version integer NOT NULL DEFAULT 1;

CREATE TABLE policy_versions (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  policy_id uuid NOT NULL REFERENCES policies(id) ON DELETE CASCADE,
  version integer NOT NULL,
  name text NOT NULL,
  enabled boolean NOT NULL,
  rules_json jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (policy_id, version)
);

CREATE INDEX policy_versions_tenant_idx ON policy_versions (tenant_id, policy_id, version DESC);

INSERT INTO policy_versions (tenant_id, policy_id, version, name, enabled, rules_json, created_at)
SELECT tenant_id, id, current_version, name, enabled, rules_json, created_at
FROM policies;
