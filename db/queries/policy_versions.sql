-- name: InsertPolicyVersion :one
INSERT INTO policy_versions (tenant_id, policy_id, version, name, enabled, rules_json)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListPolicyVersions :many
SELECT *
FROM policy_versions
WHERE tenant_id = $1
  AND policy_id = $2
ORDER BY version DESC;

-- name: GetPolicyVersion :one
SELECT *
FROM policy_versions
WHERE tenant_id = $1
  AND policy_id = $2
  AND version = $3;
