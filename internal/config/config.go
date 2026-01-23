package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL               string
	HTTPAddr                  string
	WorkerID                  string
	WorkerCount               int
	PollInterval              time.Duration
	LockTimeout               time.Duration
	ScanDuration              time.Duration
	AuditRetentionDays        int
	AuditRetentionInterval    time.Duration
	AuditRetentionDryRun      bool
	APIKeyRotationGrace       time.Duration
	APIKeyCleanupInterval     time.Duration
	RateLimitRPS              float64
	RateLimitBurst            int
	RateLimitExportRPS        float64
	RateLimitExportBurst      int
	RateLimitIngestRPS        float64
	RateLimitIngestBurst      int
	DeadJobReplayLimit        int
	BackoffBase               time.Duration
	BackoffMax                time.Duration
	TracingEnabled            bool
	TracingEndpoint           string
	TracingServiceName        string
	TracingInsecure           bool
	APIKeyExpiryAlertWindow   time.Duration
	APIKeyExpiryAlertInterval time.Duration
	AuditExportAdminOnly      bool
}

func Load() Config {
	databaseURL := getenv("DATABASE_URL", "")
	if databaseURL == "" {
		databaseURL = getenvFile("DATABASE_URL_FILE")
	}
	if databaseURL == "" {
		databaseURL = "postgres://dlp:dlp@localhost:5432/dlp"
	}
	return Config{
		DatabaseURL:               databaseURL,
		HTTPAddr:                  getenv("HTTP_ADDR", ":8080"),
		WorkerID:                  getenv("WORKER_ID", "worker-1"),
		WorkerCount:               getenvInt("WORKER_COUNT", 4),
		PollInterval:              getenvDuration("WORKER_POLL_INTERVAL", 500*time.Millisecond),
		LockTimeout:               getenvDuration("WORKER_LOCK_TIMEOUT", 30*time.Second),
		ScanDuration:              getenvDuration("SCAN_DURATION", 250*time.Millisecond),
		AuditRetentionDays:        getenvInt("AUDIT_RETENTION_DAYS", 0),
		AuditRetentionInterval:    getenvDuration("AUDIT_RETENTION_INTERVAL", 24*time.Hour),
		AuditRetentionDryRun:      getenvBool("AUDIT_RETENTION_DRY_RUN", false),
		APIKeyRotationGrace:       getenvDuration("API_KEY_ROTATION_GRACE", 0),
		APIKeyCleanupInterval:     getenvDuration("API_KEY_CLEANUP_INTERVAL", 5*time.Minute),
		RateLimitRPS:              getenvFloat("RATE_LIMIT_RPS", 0),
		RateLimitBurst:            getenvInt("RATE_LIMIT_BURST", 0),
		RateLimitExportRPS:        getenvFloat("RATE_LIMIT_EXPORT_RPS", 0),
		RateLimitExportBurst:      getenvInt("RATE_LIMIT_EXPORT_BURST", 0),
		RateLimitIngestRPS:        getenvFloat("RATE_LIMIT_INGEST_RPS", 0),
		RateLimitIngestBurst:      getenvInt("RATE_LIMIT_INGEST_BURST", 0),
		DeadJobReplayLimit:        getenvInt("DEAD_JOB_REPLAY_LIMIT", 100),
		BackoffBase:               getenvDuration("BACKOFF_BASE", 1*time.Second),
		BackoffMax:                getenvDuration("BACKOFF_MAX", 2*time.Minute),
		TracingEnabled:            getenvBool("TRACING_ENABLED", false),
		TracingEndpoint:           getenv("TRACING_ENDPOINT", ""),
		TracingServiceName:        getenv("TRACING_SERVICE_NAME", "shieldly"),
		TracingInsecure:           getenvBool("TRACING_INSECURE", true),
		APIKeyExpiryAlertWindow:   getenvDuration("API_KEY_EXPIRY_ALERT_WINDOW", 7*24*time.Hour),
		APIKeyExpiryAlertInterval: getenvDuration("API_KEY_EXPIRY_ALERT_INTERVAL", 15*time.Minute),
		AuditExportAdminOnly:      getenvBool("AUDIT_EXPORT_ADMIN_ONLY", true),
	}
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getenvFile(key string) string {
	path := os.Getenv(key)
	if path == "" {
		return ""
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func getenvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getenvBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getenvFloat(key string, fallback float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
