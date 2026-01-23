-- name: EnsureScanJob :exec
INSERT INTO scan_jobs (tenant_id, file_id, state)
VALUES ($1, $2, 'queued')
ON CONFLICT (file_id) DO NOTHING;

-- name: GetScanJobByID :one
SELECT *
FROM scan_jobs
WHERE tenant_id = $1
  AND id = $2;

-- name: ClaimScanJobs :many
WITH candidates AS (
  SELECT id
  FROM scan_jobs
  WHERE (
      state IN ('queued', 'failed')
      AND run_after <= now()
    )
    OR (
      state = 'running'
      AND locked_at IS NOT NULL
      AND locked_at < now() - $3::interval
    )
  ORDER BY run_after, created_at
  FOR UPDATE SKIP LOCKED
  LIMIT $2
)
UPDATE scan_jobs
SET state = 'running',
    locked_at = now(),
    locked_by = $1,
    attempts = attempts + 1,
    updated_at = now()
WHERE id IN (SELECT id FROM candidates)
RETURNING *;

-- name: MarkScanJobSucceeded :one
UPDATE scan_jobs
SET state = 'succeeded',
    locked_at = NULL,
    locked_by = NULL,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: MarkScanJobFailed :one
UPDATE scan_jobs
SET state = 'failed',
    run_after = $3,
    last_error = $4,
    locked_at = NULL,
    locked_by = NULL,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: MarkScanJobDead :one
UPDATE scan_jobs
SET state = 'dead',
    last_error = $3,
    locked_at = NULL,
    locked_by = NULL,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: ListDeadScanJobs :many
SELECT *
FROM scan_jobs
WHERE tenant_id = $1
  AND state = 'dead'
  AND ($2::timestamptz IS NULL OR updated_at < $2)
ORDER BY updated_at DESC
LIMIT $3;

-- name: RequeueDeadScanJobs :many
UPDATE scan_jobs
SET state = 'queued',
    attempts = 0,
    last_error = NULL,
    run_after = now(),
    locked_at = NULL,
    locked_by = NULL,
    updated_at = now()
WHERE tenant_id = $1
  AND state = 'dead'
  AND id = ANY($2::uuid[])
RETURNING *;
