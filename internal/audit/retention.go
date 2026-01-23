package audit

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"shieldly/internal/store"
)

type Retention struct {
	Store     *store.Store
	Logger    *log.Logger
	Interval  time.Duration
	Retention time.Duration
	DryRun    bool
}

func (r *Retention) Start(ctx context.Context) {
	if r.Store == nil || r.Retention <= 0 {
		return
	}
	if r.Interval <= 0 {
		r.Interval = 24 * time.Hour
	}

	r.runCleanup(ctx)

	ticker := time.NewTicker(r.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.runCleanup(ctx)
		}
	}
}

func (r *Retention) runCleanup(ctx context.Context) {
	cutoff, ok := retentionCutoff(time.Now(), r.Retention)
	if !ok {
		return
	}

	if r.DryRun {
		count, err := r.Store.Queries.CountAuditLogsBefore(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
		if err != nil {
			if r.Logger != nil {
				r.Logger.Printf("audit retention dry-run failed: %v", err)
			}
			return
		}
		if r.Logger != nil {
			r.Logger.Printf("audit retention dry-run would delete %d rows", count)
		}
		return
	}

	deleted, err := r.Store.Queries.DeleteAuditLogsBefore(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
	if err != nil {
		if r.Logger != nil {
			r.Logger.Printf("audit retention cleanup failed: %v", err)
		}
		return
	}
	if r.Logger != nil && deleted > 0 {
		r.Logger.Printf("audit retention deleted %d rows", deleted)
	}
}

func retentionCutoff(now time.Time, retention time.Duration) (time.Time, bool) {
	if retention <= 0 {
		return time.Time{}, false
	}
	return now.Add(-retention), true
}
