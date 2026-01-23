package worker

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"shieldly/internal/store"
	sqlc "shieldly/internal/store/sqlc"
)

type Dispatcher struct {
	Store        *store.Store
	Pool         *Pool
	Logger       *log.Logger
	PollInterval time.Duration
	LockTimeout  time.Duration
	WorkerID     string
}

func (d *Dispatcher) Start(ctx context.Context) {
	if d.PollInterval <= 0 {
		d.PollInterval = 500 * time.Millisecond
	}
	if d.LockTimeout <= 0 {
		d.LockTimeout = 30 * time.Second
	}

	ticker := time.NewTicker(d.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.claimAndDispatch(ctx)
		}
	}
}

func (d *Dispatcher) claimAndDispatch(ctx context.Context) {
	capacity := d.Pool.Available()
	if capacity <= 0 {
		return
	}

	jobs, err := d.Store.Queries.ClaimScanJobs(ctx, sqlc.ClaimScanJobsParams{
		LockedBy: pgtype.Text{String: d.WorkerID, Valid: true},
		Limit:    int32(capacity),
		Column3:  intervalFromDuration(d.LockTimeout),
	})
	if err != nil {
		if d.Logger != nil {
			d.Logger.Printf("claim scan jobs failed: %v", err)
		}
		return
	}

	for _, job := range jobs {
		if ok := d.Pool.Submit(job); !ok {
			if d.Logger != nil {
				d.Logger.Printf("job queue full, dropping claimed job %s", uuidString(job.ID))
			}
		}
	}
}

func intervalFromDuration(value time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: value.Microseconds(), Valid: true}
}
