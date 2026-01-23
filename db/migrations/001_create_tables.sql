CREATE TABLE tenants (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE files (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  content_hash text NOT NULL,
  filename text NOT NULL,
  mime_type text NOT NULL,
  size_bytes bigint NOT NULL,
  source text,
  status text NOT NULL,
  decision text,
  decision_reason text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT files_status_chk CHECK (status IN ('pending', 'scanning', 'allowed', 'blocked', 'error')),
  CONSTRAINT files_decision_chk CHECK (decision IS NULL OR decision IN ('allow', 'block')),
  CONSTRAINT files_size_chk CHECK (size_bytes >= 0),
  UNIQUE (tenant_id, content_hash)
);

CREATE INDEX files_tenant_created_at_idx ON files (tenant_id, created_at DESC);
CREATE INDEX files_tenant_status_idx ON files (tenant_id, status);

CREATE TABLE policies (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  rules_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX policies_tenant_idx ON policies (tenant_id);

CREATE TABLE scan_jobs (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  file_id uuid NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  state text NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  max_attempts integer NOT NULL DEFAULT 5,
  run_after timestamptz NOT NULL DEFAULT now(),
  locked_at timestamptz,
  locked_by text,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT scan_jobs_state_chk CHECK (state IN ('queued', 'running', 'succeeded', 'failed', 'dead')),
  CONSTRAINT scan_jobs_attempts_chk CHECK (attempts >= 0 AND max_attempts >= 0),
  UNIQUE (file_id)
);

CREATE INDEX scan_jobs_state_run_after_idx ON scan_jobs (state, run_after);
CREATE INDEX scan_jobs_tenant_state_idx ON scan_jobs (tenant_id, state);

CREATE TABLE audit_logs (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  event_time timestamptz NOT NULL DEFAULT now(),
  actor text NOT NULL,
  event_type text NOT NULL,
  entity_type text NOT NULL,
  entity_id uuid NOT NULL,
  details_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  request_id text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_logs_tenant_event_time_idx ON audit_logs (tenant_id, event_time DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity_type, entity_id);
