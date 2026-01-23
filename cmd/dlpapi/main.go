package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/time/rate"
	"shieldly/internal/audit"
	"shieldly/internal/auth"
	"shieldly/internal/config"
	"shieldly/internal/httpapi"
	"shieldly/internal/observability"
	"shieldly/internal/store"
	"shieldly/internal/worker"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.LUTC)
	obsLogger := observability.NewLogger(os.Stdout)
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		logger.Fatalf("invalid config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL, store.StoreConfig{APIKeyRotationGrace: cfg.APIKeyRotationGrace})
	if err != nil {
		logger.Fatalf("db connection failed: %v", err)
	}
	defer st.Close()

	metrics := observability.NewMetrics(prometheus.DefaultRegisterer, prometheus.DefaultGatherer)
	rateLimiter := httpapi.NewRateLimiter(rate.Limit(cfg.RateLimitRPS), cfg.RateLimitBurst, metrics, obsLogger)
	exportLimiter := httpapi.NewRateLimiter(rate.Limit(cfg.RateLimitExportRPS), cfg.RateLimitExportBurst, metrics, obsLogger)
	ingestLimiter := httpapi.NewRateLimiter(rate.Limit(cfg.RateLimitIngestRPS), cfg.RateLimitIngestBurst, metrics, obsLogger)
	if rateLimiter != nil {
		rateLimiter.Cleanup(30 * time.Minute)
	}
	if exportLimiter != nil {
		exportLimiter.Cleanup(30 * time.Minute)
	}
	if ingestLimiter != nil {
		ingestLimiter.Cleanup(30 * time.Minute)
	}
	server := httpapi.NewServer(st, logger, metrics, obsLogger, rateLimiter, exportLimiter, ingestLimiter, cfg.DeadJobReplayLimit, cfg.AuditExportAdminOnly)

	shutdownTracing, err := observability.InitTracing(ctx, observability.TracingConfig{
		Enabled:     cfg.TracingEnabled,
		Endpoint:    cfg.TracingEndpoint,
		ServiceName: cfg.TracingServiceName,
		Insecure:    cfg.TracingInsecure,
	})
	if err != nil {
		logger.Fatalf("tracing init failed: %v", err)
	}
	defer func() {
		_ = shutdownTracing(context.Background())
	}()

	handler := server.Routes()
	if cfg.TracingEnabled {
		handler = otelhttp.NewHandler(handler, "http")
	}
	httpServer := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: handler,
	}

	processor := &worker.Processor{
		Store:        st,
		Logger:       logger,
		ScanDuration: cfg.ScanDuration,
		Metrics:      metrics,
		ObsLogger:    obsLogger,
		BackoffBase:  cfg.BackoffBase,
		BackoffMax:   cfg.BackoffMax,
	}
	pool := worker.NewPool(cfg.WorkerCount, processor, logger, metrics)
	dispatcher := &worker.Dispatcher{
		Store:        st,
		Pool:         pool,
		Logger:       logger,
		PollInterval: cfg.PollInterval,
		LockTimeout:  cfg.LockTimeout,
		WorkerID:     cfg.WorkerID,
	}
	retention := &audit.Retention{
		Store:     st,
		Logger:    logger,
		Interval:  cfg.AuditRetentionInterval,
		Retention: time.Duration(cfg.AuditRetentionDays) * 24 * time.Hour,
		DryRun:    cfg.AuditRetentionDryRun,
	}
	cleanup := &auth.Cleanup{
		Store:    st,
		Logger:   logger,
		Interval: cfg.APIKeyCleanupInterval,
	}
	expiryAlert := &auth.ExpiryAlert{
		Store:    st,
		Logger:   logger,
		Metrics:  metrics,
		Interval: cfg.APIKeyExpiryAlertInterval,
		Window:   cfg.APIKeyExpiryAlertWindow,
	}

	pool.Start(ctx)
	go dispatcher.Start(ctx)
	go retention.Start(ctx)
	go cleanup.Start(ctx)
	go expiryAlert.Start(ctx)

	go func() {
		logger.Printf("http listening on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool.Stop()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Printf("http shutdown error: %v", err)
	}
}
