# Staging and Production Checklist

## Configuration

- [ ] `DATABASE_URL` from secrets store
- [ ] `RATE_LIMIT_RPS` and `RATE_LIMIT_BURST` set for tenant load
- [ ] `RATE_LIMIT_EXPORT_RPS` and `RATE_LIMIT_EXPORT_BURST` set
- [ ] `AUDIT_RETENTION_DAYS` set to policy
- [ ] `API_KEY_ROTATION_GRACE` and expiry alert window set
- [ ] `TRACING_ENABLED` and `TRACING_ENDPOINT` configured if tracing is required

## Database

- [ ] Migrations applied
- [ ] Backups and PITR enabled
- [ ] Connection limits sized to worker count

## Security

- [ ] `AUDIT_EXPORT_ADMIN_ONLY` enabled if required
- [ ] Secrets stored in managed secret store
- [ ] TLS at the load balancer or ingress

## Operations

- [ ] Prometheus scraping `/metrics`
- [ ] Alert rules loaded (see `observability/alerts.yml`)
- [ ] Alert routing configured (see `observability/alertmanager.yml`)
- [ ] SLOs reviewed (see `docs/operations/slo.md`)
- [ ] Runbooks accessible to on-call
