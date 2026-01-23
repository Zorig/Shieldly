-- name: CreateTenant :one
INSERT INTO tenants (name)
VALUES ($1)
RETURNING *;

-- name: GetTenantByID :one
SELECT *
FROM tenants
WHERE id = $1;

-- name: UpdateTenantQuotas :one
UPDATE tenants
SET max_files_per_day = $2,
    max_bytes_per_day = $3
WHERE id = $1
RETURNING *;

-- name: ListTenants :many
SELECT *
FROM tenants
ORDER BY created_at DESC;
