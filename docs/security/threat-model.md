# Threat Model

This document outlines the primary threats and mitigations for Shieldly.

## Assets

- Tenant data (file metadata, policies)
- Audit logs (immutable record of decisions)
- API keys (authentication secrets)

## Threats and mitigations

### Unauthorized access

- Mitigation: API keys with tenant scoping and role enforcement
- Mitigation: Optional tenant header validation
- Mitigation: Rate limiting per tenant

### Data leakage across tenants

- Mitigation: All queries scoped by `tenant_id`
- Mitigation: Audit export requires admin role

### API key compromise

- Mitigation: Keys stored as SHA-256 hashes only
- Mitigation: Rotation with grace and revocation workflow
- Mitigation: Expiry alerts via `shieldly_api_key_expiring`

### Audit tampering

- Mitigation: Audit logs are append-only
- Mitigation: Export is read-only and rate limited

### Audit export controls

- Use pagination with the `before` cursor and `limit` when exporting.
- Keep export limits conservative (default cap 2000 per request).
- Restrict export to `admin` role only if stricter governance is required.
- Apply tighter rate limits for export-heavy tenants to avoid abuse.

### Denial of service

- Mitigation: Rate limiting with 429 responses
- Mitigation: Bounded worker pool and job claiming

## Open risks

- No centralized identity provider or user auth
- No WAF or network-layer protection
- No tamper-evident audit storage (e.g., WORM)
