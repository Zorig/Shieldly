#!/usr/bin/env bash
set -euo pipefail

API_URL=${API_URL:-http://localhost:8080}
API_KEY=${API_KEY:-}

if ! command -v jq >/dev/null 2>&1; then
  echo "jq is required for this script"
  exit 1
fi

if [ -z "$API_KEY" ]; then
  echo "API_KEY is required. Export API_KEY with a valid admin key."
  exit 1
fi

echo "Starting E2E smoke test..."

echo "Health check"
curl -sS "$API_URL/healthz" >/dev/null

echo "Create policy"
POLICY_RESPONSE=$(curl -sS -w "\n%{http_code}" -X POST "$API_URL/v1/policies" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"name":"Block EXE","enabled":true,"rules_json":{"block_mime_types":["application/x-msdownload"]}}')
POLICY_STATUS=$(echo "$POLICY_RESPONSE" | tail -n 1)
POLICY_BODY=$(echo "$POLICY_RESPONSE" | sed '$d')
if [ "$POLICY_STATUS" != "201" ]; then
  echo "Policy create failed with status $POLICY_STATUS"
  echo "$POLICY_BODY"
  exit 1
fi
POLICY_ID=$(echo "$POLICY_BODY" | jq -r '.id')
if [ -z "$POLICY_ID" ] || [ "$POLICY_ID" = "null" ]; then
  echo "Policy ID missing"
  exit 1
fi

echo "Ingest file"
FILE_RESPONSE=$(curl -sS -w "\n%{http_code}" -X POST "$API_URL/v1/files" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"content_hash":"sha256:e2e","filename":"evil.exe","mime_type":"application/x-msdownload","size_bytes":1234}')
FILE_STATUS=$(echo "$FILE_RESPONSE" | tail -n 1)
FILE_BODY=$(echo "$FILE_RESPONSE" | sed '$d')
if [ "$FILE_STATUS" != "201" ] && [ "$FILE_STATUS" != "200" ]; then
  echo "File ingest failed with status $FILE_STATUS"
  echo "$FILE_BODY"
  exit 1
fi
FILE_ID=$(echo "$FILE_BODY" | jq -r '.id')
if [ -z "$FILE_ID" ] || [ "$FILE_ID" = "null" ]; then
  echo "File ID missing"
  exit 1
fi

echo "Fetch file"
FILE_STATUS_JSON=$(curl -sS -H "X-API-Key: $API_KEY" "$API_URL/v1/files/$FILE_ID")
FILE_STATE=$(echo "$FILE_STATUS_JSON" | jq -r '.status')
if [ -z "$FILE_STATE" ] || [ "$FILE_STATE" = "null" ]; then
  echo "File status missing"
  exit 1
fi

echo "List audit logs"
AUDIT_JSON=$(curl -sS -H "X-API-Key: $API_KEY" "$API_URL/v1/audit?event_type=file_ingested&entity_type=file&limit=5")
AUDIT_EVENT=$(echo "$AUDIT_JSON" | jq -r '.items[0].event_type')
if [ -z "$AUDIT_EVENT" ] || [ "$AUDIT_EVENT" = "null" ]; then
  echo "Audit event missing"
  exit 1
fi

echo "List policies"
curl -sS -H "X-API-Key: $API_KEY" "$API_URL/v1/policies" >/dev/null

echo "E2E smoke test complete."
echo "Policy ID: $POLICY_ID"
echo "File ID: $FILE_ID"
echo "File status: $FILE_STATE"
echo "Latest audit event: $AUDIT_EVENT"
