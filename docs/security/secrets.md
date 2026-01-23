# Secrets Management

This project expects secrets to be provided via environment variables. Do not commit secrets.

## Required secrets

- `DATABASE_URL` (production should use a managed secret store)
- `DATABASE_URL_FILE` (path to file containing the database URL)
- `API keys` (seeded by admin via `shieldlyctl` or secure SQL migration)

## Recommendations

- Use a managed secrets store (AWS Secrets Manager, GCP Secret Manager, Vault)
- Rotate API keys regularly and use `API_KEY_ROTATION_GRACE` to avoid downtime
- Audit exports should be restricted to admin roles and rate limited

## Encryption at rest

Shieldly relies on the environment to provide encryption at rest. Examples:

- Local dev: disk encryption or encrypted Docker volume
- Cloud: managed Postgres with storage encryption enabled

## Local development

Use `.env` files with docker-compose (not committed) or export env vars in your shell.
