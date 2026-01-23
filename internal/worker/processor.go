package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"shieldly/internal/observability"
	"shieldly/internal/policy"
	"shieldly/internal/store"
	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type Processor struct {
	Store        *store.Store
	Logger       *log.Logger
	ScanDuration time.Duration
	PolicyEngine *policy.Engine
	Metrics      *observability.Metrics
	ObsLogger    *observability.Logger
	BackoffBase  time.Duration
	BackoffMax   time.Duration
}

func (p *Processor) Process(ctx context.Context, job sqlc.ScanJob) error {
	if p.ObsLogger != nil {
		p.ObsLogger.Info(jobContext(job), "job_started", observability.Fields{
			"job_id":  uuidString(job.ID),
			"file_id": uuidString(job.FileID),
			"attempt": job.Attempts,
		})
	}
	err := p.process(ctx, job)
	if err != nil {
		if p.Metrics != nil {
			p.Metrics.RecordJob("failed")
		}
		if p.ObsLogger != nil {
			p.ObsLogger.Error(jobContext(job), "job_failed", observability.Fields{
				"job_id":  uuidString(job.ID),
				"file_id": uuidString(job.FileID),
				"error":   err.Error(),
			})
		}
		return err
	}
	if p.Metrics != nil {
		p.Metrics.RecordJob("succeeded")
	}
	if p.ObsLogger != nil {
		p.ObsLogger.Info(jobContext(job), "job_succeeded", observability.Fields{
			"job_id":  uuidString(job.ID),
			"file_id": uuidString(job.FileID),
		})
	}
	return nil
}

func (p *Processor) process(ctx context.Context, job sqlc.ScanJob) error {
	if p.ScanDuration <= 0 {
		p.ScanDuration = 250 * time.Millisecond
	}
	engine := p.PolicyEngine
	if engine == nil {
		engine = &policy.Engine{}
	}

	file, err := p.markScanning(ctx, job)
	if err != nil {
		return p.failJob(ctx, job, err)
	}

	time.Sleep(p.ScanDuration)

	policies, err := p.loadPolicies(ctx, job)
	if err != nil {
		return p.failJob(ctx, job, err)
	}

	decision := evaluateDecision(engine, file, policies)

	if err := p.markDecision(ctx, job, decision.Action, decision.Reason); err != nil {
		return p.failJob(ctx, job, err)
	}

	return nil
}

func evaluateDecision(engine *policy.Engine, file sqlc.File, policies []policy.Policy) policy.Decision {
	if engine == nil {
		engine = &policy.Engine{}
	}

	return engine.Evaluate(policy.File{
		Filename:  file.Filename,
		MimeType:  file.MimeType,
		SizeBytes: file.SizeBytes,
	}, policies)
}

func (p *Processor) loadPolicies(ctx context.Context, job sqlc.ScanJob) ([]policy.Policy, error) {
	rows, err := p.Store.Queries.ListEnabledPolicies(ctx, job.TenantID)
	if err != nil {
		return nil, err
	}

	policies := make([]policy.Policy, 0, len(rows))
	for _, row := range rows {
		var rules policy.Rules
		if err := json.Unmarshal(row.RulesJson, &rules); err != nil {
			if p.Logger != nil {
				p.Logger.Printf("invalid policy rules for %s: %v", uuidString(row.ID), err)
			}
			continue
		}
		policies = append(policies, policy.Policy{
			Name:  row.Name,
			Rules: rules,
		})
	}

	return policies, nil
}

func (p *Processor) markScanning(ctx context.Context, job sqlc.ScanJob) (sqlc.File, error) {
	tx, err := p.Store.Pool.Begin(ctx)
	if err != nil {
		return sqlc.File{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := sqlc.New(tx)
	file, err := queries.GetFileByID(ctx, sqlc.GetFileByIDParams{
		TenantID: job.TenantID,
		ID:       job.FileID,
	})
	if err != nil {
		return sqlc.File{}, err
	}

	if _, err := queries.UpdateFileStatus(ctx, sqlc.UpdateFileStatusParams{
		TenantID: job.TenantID,
		ID:       job.FileID,
		Status:   "scanning",
	}); err != nil {
		return sqlc.File{}, err
	}

	details, err := json.Marshal(map[string]any{
		"file_id":      uuidString(file.ID),
		"filename":     file.Filename,
		"mime_type":    file.MimeType,
		"size_bytes":   file.SizeBytes,
		"content_hash": file.ContentHash,
	})
	if err != nil {
		return sqlc.File{}, err
	}

	if _, err := queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		TenantID:    job.TenantID,
		Actor:       "system",
		EventType:   "scan_started",
		EntityType:  "job",
		EntityID:    job.ID,
		DetailsJson: details,
		RequestID:   pgtype.Text{},
	}); err != nil {
		return sqlc.File{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return sqlc.File{}, err
	}

	return file, nil
}

func (p *Processor) markDecision(ctx context.Context, job sqlc.ScanJob, decision, reason string) error {
	tx, err := p.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := sqlc.New(tx)
	status := "allowed"
	if decision == "block" {
		status = "blocked"
	}

	if _, err := queries.UpdateFileDecision(ctx, sqlc.UpdateFileDecisionParams{
		TenantID:       job.TenantID,
		ID:             job.FileID,
		Status:         status,
		Decision:       pgtype.Text{String: decision, Valid: true},
		DecisionReason: pgtype.Text{String: reason, Valid: true},
	}); err != nil {
		return err
	}

	details, err := json.Marshal(map[string]any{
		"decision": decision,
		"reason":   reason,
	})
	if err != nil {
		return err
	}

	if _, err := queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		TenantID:    job.TenantID,
		Actor:       "system",
		EventType:   "scan_decided",
		EntityType:  "job",
		EntityID:    job.ID,
		DetailsJson: details,
		RequestID:   pgtype.Text{},
	}); err != nil {
		return err
	}

	if _, err := queries.MarkScanJobSucceeded(ctx, sqlc.MarkScanJobSucceededParams{
		TenantID: job.TenantID,
		ID:       job.ID,
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (p *Processor) failJob(ctx context.Context, job sqlc.ScanJob, cause error) error {
	if cause == nil {
		cause = errors.New("unknown job failure")
	}

	message := cause.Error()
	if len(message) > 1024 {
		message = message[:1024]
	}

	if job.Attempts >= job.MaxAttempts {
		return p.markDead(ctx, job, message)
	}

	return p.markFailed(ctx, job, message)
}

func (p *Processor) markFailed(ctx context.Context, job sqlc.ScanJob, message string) error {
	runAfter := time.Now().Add(backoffDuration(job.Attempts, p.BackoffBase, p.BackoffMax))
	_, err := p.Store.Queries.MarkScanJobFailed(ctx, sqlc.MarkScanJobFailedParams{
		TenantID:  job.TenantID,
		ID:        job.ID,
		RunAfter:  pgtype.Timestamptz{Time: runAfter, Valid: true},
		LastError: pgtype.Text{String: message, Valid: true},
	})
	if err != nil {
		return err
	}

	if _, err := p.Store.Queries.UpdateFileStatus(ctx, sqlc.UpdateFileStatusParams{
		TenantID: job.TenantID,
		ID:       job.FileID,
		Status:   "pending",
	}); err != nil {
		return err
	}

	details, err := json.Marshal(map[string]any{
		"error": message,
	})
	if err != nil {
		return err
	}

	_, err = p.Store.Queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		TenantID:    job.TenantID,
		Actor:       "system",
		EventType:   "scan_failed",
		EntityType:  "job",
		EntityID:    job.ID,
		DetailsJson: details,
		RequestID:   pgtype.Text{},
	})
	return err
}

func (p *Processor) markDead(ctx context.Context, job sqlc.ScanJob, message string) error {
	if _, err := p.Store.Queries.MarkScanJobDead(ctx, sqlc.MarkScanJobDeadParams{
		TenantID:  job.TenantID,
		ID:        job.ID,
		LastError: pgtype.Text{String: message, Valid: true},
	}); err != nil {
		return err
	}
	if p.ObsLogger != nil {
		p.ObsLogger.Error(jobContext(job), "job_dead", observability.Fields{
			"job_id":  uuidString(job.ID),
			"file_id": uuidString(job.FileID),
			"error":   message,
		})
	}

	if _, err := p.Store.Queries.UpdateFileStatus(ctx, sqlc.UpdateFileStatusParams{
		TenantID: job.TenantID,
		ID:       job.FileID,
		Status:   "error",
	}); err != nil {
		return err
	}

	details, err := json.Marshal(map[string]any{
		"error": message,
	})
	if err != nil {
		return err
	}

	_, err = p.Store.Queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		TenantID:    job.TenantID,
		Actor:       "system",
		EventType:   "scan_dead",
		EntityType:  "job",
		EntityID:    job.ID,
		DetailsJson: details,
		RequestID:   pgtype.Text{},
	})
	return err
}

func jobContext(job sqlc.ScanJob) context.Context {
	if !job.TenantID.Valid {
		return context.Background()
	}
	return tenant.WithTenantID(context.Background(), uuid.UUID(job.TenantID.Bytes))
}
