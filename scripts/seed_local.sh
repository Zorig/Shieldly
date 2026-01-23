#!/usr/bin/env bash
set -euo pipefail

API_KEY_NAME=${API_KEY_NAME:-local-dev}
TENANT_NAME=${TENANT_NAME:-Local Tenant}

if ! command -v openssl >/dev/null 2>&1; then
  echo "openssl is required"
  exit 1
fi

KEY=$(openssl rand -hex 32)
TENANT_ID=$(docker compose exec -T postgres psql -X -q -U dlp -d dlp -t -A -c "INSERT INTO tenants (name) VALUES ('$TENANT_NAME') RETURNING id;" | head -n 1 | tr -d '[:space:]')

docker compose exec -T postgres psql -X -q -U dlp -d dlp -t -A -c "INSERT INTO api_keys (tenant_id, key_hash, name, role) VALUES ('$TENANT_ID', encode(digest('$KEY','sha256'),'hex'), '$API_KEY_NAME', 'admin');" >/dev/null

echo "Tenant ID: $TENANT_ID"
echo "API Key: $KEY"
