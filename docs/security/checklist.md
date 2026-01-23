# Security Checklist

## Export controls

- [ ] `AUDIT_EXPORT_ADMIN_ONLY` enabled if required
- [ ] Rate limits set for export endpoints
- [ ] Export limit capped to 2000 records per request

## API key governance

- [ ] Expiry alerts enabled
- [ ] Rotation grace window set
- [ ] Revocation workflow documented

## Data protection

- [ ] Encryption at rest enabled for the Postgres volume
- [ ] Backups encrypted and access controlled
