-- name: CreatePolicy :one
INSERT INTO policies (tenant_id, name, enabled, rules_json, current_version)
VALUES ($1, $2, $3, $4, 1)
RETURNING *;

-- name: GetPolicyByID :one
SELECT *
FROM policies
WHERE tenant_id = $1
  AND id = $2;

-- name: ListPolicies :many
SELECT *
FROM policies
WHERE tenant_id = $1
ORDER BY created_at DESC;

-- name: ListEnabledPolicies :many
SELECT *
FROM policies
WHERE tenant_id = $1
  AND enabled = true
ORDER BY created_at DESC;

-- name: UpdatePolicy :one
UPDATE policies
SET name = $3,
    enabled = $4,
    rules_json = $5,
    current_version = current_version + 1,
    updated_at = now()
WHERE tenant_id = $1
  AND id = $2
RETURNING *;

-- name: DeletePolicy :exec
DELETE FROM policies
WHERE tenant_id = $1
  AND id = $2;
