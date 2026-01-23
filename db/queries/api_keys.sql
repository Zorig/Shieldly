-- name: CreateAPIKey :one
INSERT INTO api_keys (tenant_id, key_hash, name, role, expires_at, rotated_from, revoke_after)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetAPIKeyByHash :one
SELECT *
FROM api_keys
WHERE key_hash = $1;

-- name: GetAPIKeyByID :one
SELECT *
FROM api_keys
WHERE tenant_id = $1
  AND id = $2;

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = now()
WHERE id = $1;

-- name: ListAPIKeys :many
SELECT id, tenant_id, name, role, created_at, last_used_at, expires_at, revoked_at, rotated_from, revoke_after
FROM api_keys
WHERE tenant_id = $1
  AND (
    NULLIF($2, '') IS NULL
    OR (
      $2 = 'active'
      AND revoked_at IS NULL
      AND (revoke_after IS NULL OR revoke_after > now())
      AND (expires_at IS NULL OR expires_at > now())
    )
    OR (
      $2 = 'expired'
      AND expires_at IS NOT NULL
      AND expires_at <= now()
    )
    OR (
      $2 = 'revoked'
      AND (revoked_at IS NOT NULL OR (revoke_after IS NOT NULL AND revoke_after <= now()))
    )
  )
ORDER BY created_at DESC;

-- name: DeleteAPIKey :exec
DELETE FROM api_keys
WHERE tenant_id = $1
  AND id = $2;

-- name: RevokeAPIKey :exec
UPDATE api_keys
SET revoked_at = now()
WHERE tenant_id = $1
  AND id = $2;

-- name: ScheduleAPIKeyRevoke :exec
UPDATE api_keys
SET revoke_after = $3
WHERE tenant_id = $1
  AND id = $2;

-- name: FinalizeScheduledRevocations :one
WITH updated AS (
  UPDATE api_keys
  SET revoked_at = now()
  WHERE revoked_at IS NULL
    AND revoke_after IS NOT NULL
    AND revoke_after <= now()
  RETURNING 1
)
SELECT count(*)::bigint AS revoked_count
FROM updated;

-- name: ListAPIKeysExpiringBefore :many
SELECT id, tenant_id, name, role, expires_at
FROM api_keys
WHERE expires_at IS NOT NULL
  AND expires_at <= $1
  AND revoked_at IS NULL
ORDER BY expires_at ASC;
