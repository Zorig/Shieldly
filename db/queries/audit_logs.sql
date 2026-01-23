-- name: InsertAuditLog :one
INSERT INTO audit_logs (tenant_id, event_time, actor, event_type, entity_type, entity_id, details_json, request_id)
VALUES ($1, now(), $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListAuditLogs :many
SELECT *
FROM audit_logs
WHERE tenant_id = $1
  AND (NULLIF($2, '') IS NULL OR event_type = $2)
  AND (NULLIF($3, '') IS NULL OR entity_type = $3)
  AND ($4::uuid IS NULL OR entity_id = $4)
  AND ($5::timestamptz IS NULL OR event_time < $5)
ORDER BY event_time DESC
LIMIT $6;

-- name: DeleteAuditLogsBefore :one
WITH deleted AS (
  DELETE FROM audit_logs
  WHERE event_time < $1
  RETURNING 1
)
SELECT count(*)::bigint AS deleted_count
FROM deleted;

-- name: CountAuditLogsBefore :one
SELECT count(*)::bigint AS count
FROM audit_logs
WHERE event_time < $1;
