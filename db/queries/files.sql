-- name: UpsertFile :one
INSERT INTO files (tenant_id, content_hash, filename, mime_type, size_bytes, source, status)
VALUES ($1, $2, $3, $4, $5, $6, 'pending')
ON CONFLICT (tenant_id, content_hash) DO UPDATE
SET filename = EXCLUDED.filename,
    mime_type = EXCLUDED.mime_type,
    size_bytes = EXCLUDED.size_bytes,
    source = EXCLUDED.source,
    updated_at = now()
RETURNING files.*, (xmax = 0) AS created;

-- name: GetFileByID :one
SELECT *
FROM files
WHERE tenant_id = $1
  AND id = $2;

-- name: GetFileByHash :one
SELECT *
FROM files
WHERE tenant_id = $1
  AND content_hash = $2;

-- name: ListFiles :many
SELECT *
FROM files
WHERE tenant_id = $1
  AND (NULLIF($2, '') IS NULL OR status = $2)
  AND ($3::timestamptz IS NULL OR created_at < $3)
ORDER BY created_at DESC
LIMIT $4;

-- name: UpdateFileStatus :one
UPDATE files
SET status = $3,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: UpdateFileDecision :one
UPDATE files
SET status = $3,
    decision = $4,
    decision_reason = $5,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: CountFilesSince :one
SELECT count(*)::bigint AS file_count,
       coalesce(sum(size_bytes), 0)::bigint AS total_bytes
FROM files
WHERE tenant_id = $1
  AND created_at >= $2;
