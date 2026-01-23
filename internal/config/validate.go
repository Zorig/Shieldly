package config

import "fmt"

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.RateLimitRPS > 0 && c.RateLimitBurst <= 0 {
		return fmt.Errorf("RATE_LIMIT_BURST must be > 0 when RATE_LIMIT_RPS is set")
	}
	if c.RateLimitExportRPS > 0 && c.RateLimitExportBurst <= 0 {
		return fmt.Errorf("RATE_LIMIT_EXPORT_BURST must be > 0 when RATE_LIMIT_EXPORT_RPS is set")
	}
	if c.RateLimitIngestRPS > 0 && c.RateLimitIngestBurst <= 0 {
		return fmt.Errorf("RATE_LIMIT_INGEST_BURST must be > 0 when RATE_LIMIT_INGEST_RPS is set")
	}
	if c.DeadJobReplayLimit <= 0 {
		return fmt.Errorf("DEAD_JOB_REPLAY_LIMIT must be > 0")
	}
	if c.BackoffBase <= 0 || c.BackoffMax <= 0 {
		return fmt.Errorf("BACKOFF_BASE and BACKOFF_MAX must be > 0")
	}
	if c.BackoffBase > c.BackoffMax {
		return fmt.Errorf("BACKOFF_BASE must be <= BACKOFF_MAX")
	}
	if c.TracingEnabled && c.TracingEndpoint == "" {
		return fmt.Errorf("TRACING_ENDPOINT is required when TRACING_ENABLED=true")
	}
	if c.APIKeyExpiryAlertWindow < 0 {
		return fmt.Errorf("API_KEY_EXPIRY_ALERT_WINDOW must be >= 0")
	}
	if c.APIKeyExpiryAlertInterval <= 0 {
		return fmt.Errorf("API_KEY_EXPIRY_ALERT_INTERVAL must be > 0")
	}
	return nil
}
