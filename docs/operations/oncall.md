# On-call Checklist

## Quick checks

- `GET /healthz` for service liveness
- `GET /metrics` for error rate and latency
- Review logs for `job_dead`, `auth_*`, and `rate_limited`

## Common alerts

- High error rate: inspect `/metrics` and recent deploys
- Rising dead jobs: use `docs/runbooks/dead-jobs.md`
- API key expiry alerts: check `shieldly_api_key_expiring`

## Escalation

- If errors are widespread, throttle ingestion and increase worker pool cautiously
- If audit export requests are failing, lower export limits and inspect rate limiting
