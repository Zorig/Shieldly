# Deployment Guide

This service is designed to run as a single Go binary with a Postgres backend.

## Environments

Use separate environments for local, staging, and production. Do not share databases between environments.

## Configuration

All configuration is via environment variables. At startup, configuration is validated and the process exits on invalid config.

Recommended baseline for production:

- `DATABASE_URL` from a managed secret store
- `HTTP_ADDR` set to an internal bind address
- `RATE_LIMIT_RPS` and `RATE_LIMIT_BURST` set per tenant load profile
- `API_KEY_ROTATION_GRACE` set to allow safe rotation
- `AUDIT_RETENTION_DAYS` set to your policy
- `TRACING_ENABLED` and `TRACING_ENDPOINT` set if using OTLP

## Migrations

Run migrations before deploying new versions:

```bash
make migrate
```

## Process management

Use a process manager (systemd, supervisor) or a container orchestrator. Ensure SIGTERM is delivered for graceful shutdown.

## Health checks

- `GET /healthz` for liveness
- `GET /metrics` for Prometheus scraping

## Grafana dashboard

Import `observability/grafana_dashboard.json` into Grafana for a basic service overview.

## Backups

Enable Postgres PITR or daily snapshots. Validate restore procedures in staging.
