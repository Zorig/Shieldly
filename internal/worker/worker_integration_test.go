package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"shieldly/internal/policy"
	"shieldly/internal/store"
	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/testutil"
)

func TestProcessorAppliesPolicy(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	st := &store.Store{Pool: pg.Pool, Queries: sqlc.New(pg.Pool)}
	queries := st.Queries

	tenant, err := queries.CreateTenant(context.Background(), "acme")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	rules, _ := json.Marshal(map[string]any{
		"block_mime_types": []string{"application/x-msdownload"},
	})
	_, err = queries.CreatePolicy(context.Background(), sqlc.CreatePolicyParams{
		TenantID:  tenant.ID,
		Name:      "block-exe",
		Enabled:   true,
		RulesJson: rules,
	})
	if err != nil {
		t.Fatalf("create policy: %v", err)
	}

	fileRow, err := queries.UpsertFile(context.Background(), sqlc.UpsertFileParams{
		TenantID:    tenant.ID,
		ContentHash: "sha256:test",
		Filename:    "evil.exe",
		MimeType:    "application/x-msdownload",
		SizeBytes:   1234,
		Source:      pgtype.Text{String: "agent", Valid: true},
	})
	if err != nil {
		t.Fatalf("upsert file: %v", err)
	}

	if err := queries.EnsureScanJob(context.Background(), sqlc.EnsureScanJobParams{
		TenantID: tenant.ID,
		FileID:   fileRow.ID,
	}); err != nil {
		t.Fatalf("ensure scan job: %v", err)
	}

	jobs, err := queries.ClaimScanJobs(context.Background(), sqlc.ClaimScanJobsParams{
		LockedBy: pgtype.Text{String: "test", Valid: true},
		Limit:    1,
		Column3:  pgtype.Interval{Microseconds: (10 * time.Second).Microseconds(), Valid: true},
	})
	if err != nil {
		t.Fatalf("claim scan jobs: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	processor := &Processor{Store: st, PolicyEngine: &policy.Engine{}}
	if err := processor.Process(context.Background(), jobs[0]); err != nil {
		t.Fatalf("process job: %v", err)
	}

	updated, err := queries.GetFileByID(context.Background(), sqlc.GetFileByIDParams{
		TenantID: tenant.ID,
		ID:       fileRow.ID,
	})
	if err != nil {
		t.Fatalf("get file: %v", err)
	}
	if updated.Status != "blocked" {
		t.Fatalf("expected blocked status, got %s", updated.Status)
	}
	if updated.Decision.String != "block" {
		t.Fatalf("expected decision block, got %s", updated.Decision.String)
	}

	logs, err := queries.ListAuditLogs(context.Background(), sqlc.ListAuditLogsParams{
		TenantID: tenant.ID,
		Column2:  "scan_decided",
		Column3:  "job",
		Column4:  pgtype.UUID{},
		Column5:  pgtype.Timestamptz{},
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("list audit logs: %v", err)
	}
	if len(logs) == 0 {
		t.Fatalf("expected audit log entries")
	}
}
