package auth

import (
	"context"
	"log"
	"time"

	"shieldly/internal/store"
)

type Cleanup struct {
	Store    *store.Store
	Logger   *log.Logger
	Interval time.Duration
}

func (c *Cleanup) Start(ctx context.Context) {
	if c.Store == nil {
		return
	}
	if c.Interval <= 0 {
		c.Interval = 5 * time.Minute
	}

	c.runOnce(ctx)

	ticker := time.NewTicker(c.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.runOnce(ctx)
		}
	}
}

func (c *Cleanup) runOnce(ctx context.Context) {
	count, err := c.Store.Queries.FinalizeScheduledRevocations(ctx)
	if err != nil {
		if c.Logger != nil {
			c.Logger.Printf("api key cleanup failed: %v", err)
		}
		return
	}
	if c.Logger != nil && count > 0 {
		c.Logger.Printf("api key cleanup revoked %d keys", count)
	}
}
