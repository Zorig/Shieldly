package auth

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"shieldly/internal/observability"
	"shieldly/internal/store"
)

type ExpiryAlert struct {
	Store    *store.Store
	Logger   *log.Logger
	Metrics  *observability.Metrics
	Interval time.Duration
	Window   time.Duration
}

func (e *ExpiryAlert) Start(ctx context.Context) {
	if e.Store == nil || e.Window <= 0 {
		return
	}
	if e.Interval <= 0 {
		e.Interval = 15 * time.Minute
	}

	e.runOnce(ctx)

	ticker := time.NewTicker(e.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.runOnce(ctx)
		}
	}
}

func (e *ExpiryAlert) runOnce(ctx context.Context) {
	cutoff := time.Now().Add(e.Window)
	keys, err := e.Store.Queries.ListAPIKeysExpiringBefore(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
	if err != nil {
		if e.Logger != nil {
			e.Logger.Printf("api key expiry alert failed: %v", err)
		}
		return
	}
	if e.Metrics != nil {
		e.Metrics.SetAPIKeyExpiring(len(keys))
	}
	if e.Logger != nil && len(keys) > 0 {
		e.Logger.Printf("api keys expiring within %s: %d", e.Window, len(keys))
	}
}
