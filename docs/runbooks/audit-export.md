# Audit Export Runbook

## Symptoms

- Export requests return 429
- Export responses are incomplete

## Controls

- Export limit is capped at 2000 records per request.
- Rate limiting applies per tenant.

## Export workflow

```bash
curl -H "X-API-Key: <admin>" \
  "http://localhost:8080/v1/audit/export?event_type=scan_decided&entity_type=job&limit=1000" \
  -o audit.ndjson
```

## Mitigations

- Reduce `limit` and page with `before`.
- Temporarily increase `RATE_LIMIT_RPS` for the exporting tenant if needed.
