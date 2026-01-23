# API Key Rotation Runbook

## Symptoms

- API requests failing with `API key expired` or `API key revoked`
- Elevated auth failure logs (`auth_expired_api_key`, `auth_revoked_api_key`)

## Rotation workflow

1) List keys:

```bash
go run ./cmd/shieldlyctl -api-key <admin> -cmd list
```

2) Rotate a key:

```bash
go run ./cmd/shieldlyctl -api-key <admin> -cmd rotate -id <key-id>
```

3) Distribute the new key to clients.

4) Confirm requests succeed during the grace period.

## Expiry alerts

- Monitor `shieldly_api_key_expiring`.
- Adjust `API_KEY_EXPIRY_ALERT_WINDOW` if keys are rotated too early or too late.

## Revocation

- Use `-cmd revoke -id <key-id>` when a key is compromised.
