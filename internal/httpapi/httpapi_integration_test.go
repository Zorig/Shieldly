package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prometheus/client_golang/prometheus"

	"shieldly/internal/observability"
	"shieldly/internal/store"
	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/testutil"
)

func TestHTTPAPIFlow(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	st := &store.Store{Pool: pg.Pool, Queries: sqlc.New(pg.Pool)}
	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry, registry)
	server := NewServer(st, nil, metrics, observability.NewLogger(io.Discard), nil, nil, nil, 100, false)
	api := httptest.NewServer(server.Routes())
	defer api.Close()

	adminKey, _ := seedTenantAndKey(t, st)

	fileID := ingestFile(t, api.URL, adminKey)
	getFile(t, api.URL, adminKey, fileID)
	listFiles(t, api.URL, adminKey)
	createPolicy(t, api.URL, adminKey)
	listPolicies(t, api.URL, adminKey)
	listAuditLogs(t, api.URL, adminKey)
	listAPIKeys(t, api.URL, adminKey)
}

func TestAuditExportAndDeadJobReplay(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry, registry)
	st := &store.Store{Pool: pg.Pool, Queries: sqlc.New(pg.Pool)}
	server := NewServer(st, nil, metrics, observability.NewLogger(io.Discard), nil, nil, nil, 100, false)
	api := httptest.NewServer(server.Routes())
	defer api.Close()

	adminKey, tenantID := seedTenantAndKey(t, st)
	jobID := seedDeadJob(t, st, tenantID)

	replayDeadJobs(t, api.URL, adminKey, jobID)
	verifyDeadJobAudit(t, st, tenantID)
	exportAudit(t, api.URL, adminKey)
}

func TestRateLimitHeaders(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry, registry)
	limiter := NewRateLimiter(1, 1, metrics, observability.NewLogger(io.Discard))
	st := &store.Store{Pool: pg.Pool, Queries: sqlc.New(pg.Pool)}
	server := NewServer(st, nil, metrics, observability.NewLogger(io.Discard), limiter, nil, nil, 100, false)
	api := httptest.NewServer(server.Routes())
	defer api.Close()

	adminKey, _ := seedTenantAndKey(t, st)

	resp := doRequest(t, api.URL, adminKey, http.MethodGet, "/v1/files", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "" {
		t.Fatalf("expected rate limit remaining header")
	}
	if resp.Header.Get("X-RateLimit-Route") == "" {
		t.Fatalf("expected rate limit route header")
	}
	resp.Body.Close()

	resp = doRequest(t, api.URL, adminKey, http.MethodGet, "/v1/files", nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatalf("expected retry-after header")
	}
	resp.Body.Close()
}

func TestTenantQuotaEnforcement(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry, registry)
	st := &store.Store{Pool: pg.Pool, Queries: sqlc.New(pg.Pool)}
	server := NewServer(st, nil, metrics, observability.NewLogger(io.Discard), nil, nil, nil, 100, false)
	api := httptest.NewServer(server.Routes())
	defer api.Close()

	adminKey, tenantID := seedTenantAndKey(t, st)
	setTenantQuota(t, api.URL, adminKey, 1, 1000)
	assertTenantQuotaAudit(t, st, tenantID)

	resp := doRequest(t, api.URL, adminKey, http.MethodPost, "/v1/files", map[string]any{
		"content_hash": "sha256:q1",
		"filename":     "one.txt",
		"mime_type":    "text/plain",
		"size_bytes":   10,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	assertTenantQuotaMetrics(t, registry, tenantID.String())

	resp = doRequest(t, api.URL, adminKey, http.MethodPost, "/v1/files", map[string]any{
		"content_hash": "sha256:q2",
		"filename":     "two.txt",
		"mime_type":    "text/plain",
		"size_bytes":   10,
	})
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	_ = tenantID
}

func TestPolicyDiffAndRotationGrace(t *testing.T) {
	pg := testutil.StartPostgres(t)
	defer pg.Close(t)

	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry, registry)
	st := &store.Store{
		Pool:    pg.Pool,
		Queries: sqlc.New(pg.Pool),
		Config:  store.StoreConfig{APIKeyRotationGrace: time.Hour},
	}
	server := NewServer(st, nil, metrics, observability.NewLogger(io.Discard), nil, nil, nil, 100, false)
	api := httptest.NewServer(server.Routes())
	defer api.Close()

	adminKey, _ := seedTenantAndKey(t, st)
	policyID := createPolicy(t, api.URL, adminKey)
	updatePolicy(t, api.URL, adminKey, policyID)
	assertPolicyDiff(t, api.URL, adminKey, policyID)
	rotateAPIKeyWithGrace(t, api.URL, adminKey, st)
}

func seedTenantAndKey(t *testing.T, st *store.Store) (string, pgtype.UUID) {
	t.Helper()
	ctx := context.Background()
	tenant, err := st.Queries.CreateTenant(ctx, "acme")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	key := "test-admin-key"
	hash := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(hash[:])
	_, err = st.Queries.CreateAPIKey(ctx, sqlc.CreateAPIKeyParams{
		TenantID:    tenant.ID,
		KeyHash:     keyHash,
		Name:        pgtype.Text{String: "admin", Valid: true},
		Role:        "admin",
		ExpiresAt:   pgtype.Timestamptz{},
		RotatedFrom: pgtype.UUID{},
		RevokeAfter: pgtype.Timestamptz{},
	})
	if err != nil {
		t.Fatalf("create api key: %v", err)
	}

	return key, tenant.ID
}

func ingestFile(t *testing.T, baseURL, apiKey string) string {
	t.Helper()
	body := map[string]any{
		"content_hash": "sha256:abc",
		"filename":     "report.pdf",
		"mime_type":    "application/pdf",
		"size_bytes":   1234,
	}
	resp := doRequest(t, baseURL, apiKey, http.MethodPost, "/v1/files", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	var payload struct {
		ID string `json:"id"`
	}
	decodeJSON(t, resp, &payload)
	if payload.ID == "" {
		t.Fatalf("expected file id")
	}
	return payload.ID
}

func getFile(t *testing.T, baseURL, apiKey, id string) {
	t.Helper()
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/files/"+id, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func listFiles(t *testing.T, baseURL, apiKey string) {
	t.Helper()
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/files?status=pending", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func createPolicy(t *testing.T, baseURL, apiKey string) string {
	t.Helper()
	body := map[string]any{
		"name":    "block-exe",
		"enabled": true,
		"rules_json": map[string]any{
			"block_mime_types": []string{"application/x-msdownload"},
		},
	}
	resp := doRequest(t, baseURL, apiKey, http.MethodPost, "/v1/policies", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	var payload struct {
		ID string `json:"id"`
	}
	decodeJSON(t, resp, &payload)
	if payload.ID == "" {
		t.Fatalf("expected policy id")
	}
	return payload.ID
}

func setTenantQuota(t *testing.T, baseURL, apiKey string, maxFiles int32, maxBytes int64) {
	t.Helper()
	body := map[string]any{
		"max_files_per_day": maxFiles,
		"max_bytes_per_day": maxBytes,
	}
	resp := doRequest(t, baseURL, apiKey, http.MethodPatch, "/v1/tenant", body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func assertTenantQuotaAudit(t *testing.T, st *store.Store, tenantID pgtype.UUID) {
	t.Helper()
	logs, err := st.Queries.ListAuditLogs(context.Background(), sqlc.ListAuditLogsParams{
		TenantID: tenantID,
		Column2:  "tenant_quota_updated",
		Column3:  "tenant",
		Column4:  pgtype.UUID{},
		Column5:  pgtype.Timestamptz{},
		Limit:    5,
	})
	if err != nil {
		t.Fatalf("list audit logs: %v", err)
	}
	if len(logs) == 0 {
		t.Fatalf("expected tenant quota audit log")
	}
}

func assertTenantQuotaMetrics(t *testing.T, registry *prometheus.Registry, tenantID string) {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	for _, family := range families {
		if family.GetName() != "shieldly_tenant_max_files_per_day" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "tenant_id" && label.GetValue() == tenantID {
					return
				}
			}
		}
	}
	t.Fatalf("expected tenant quota metric")
}

func seedDeadJob(t *testing.T, st *store.Store, tenantID pgtype.UUID) string {
	t.Helper()
	ctx := context.Background()
	fileRow, err := st.Queries.UpsertFile(ctx, sqlc.UpsertFileParams{
		TenantID:    tenantID,
		ContentHash: "sha256:dead",
		Filename:    "dead.txt",
		MimeType:    "text/plain",
		SizeBytes:   10,
		Source:      pgtype.Text{String: "seed", Valid: true},
	})
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if err := st.Queries.EnsureScanJob(ctx, sqlc.EnsureScanJobParams{
		TenantID: tenantID,
		FileID:   fileRow.ID,
	}); err != nil {
		t.Fatalf("ensure scan job: %v", err)
	}
	jobs, err := st.Queries.ClaimScanJobs(ctx, sqlc.ClaimScanJobsParams{
		LockedBy: pgtype.Text{String: "seed", Valid: true},
		Limit:    1,
		Column3:  pgtype.Interval{Microseconds: (10 * time.Second).Microseconds(), Valid: true},
	})
	if err != nil || len(jobs) == 0 {
		t.Fatalf("claim job: %v", err)
	}
	if _, err := st.Queries.MarkScanJobDead(ctx, sqlc.MarkScanJobDeadParams{
		TenantID:  tenantID,
		ID:        jobs[0].ID,
		LastError: pgtype.Text{String: "dead", Valid: true},
	}); err != nil {
		t.Fatalf("mark dead: %v", err)
	}
	return uuidFromPgtype(jobs[0].ID)
}

func replayDeadJobs(t *testing.T, baseURL, apiKey, jobID string) {
	t.Helper()
	body := map[string]any{"job_ids": []string{jobID}}
	resp := doRequest(t, baseURL, apiKey, http.MethodPost, "/v1/jobs/dead/replay", body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func verifyDeadJobAudit(t *testing.T, st *store.Store, tenantID pgtype.UUID) {
	t.Helper()
	logs, err := st.Queries.ListAuditLogs(context.Background(), sqlc.ListAuditLogsParams{
		TenantID: tenantID,
		Column2:  "dead_jobs_requeued",
		Column3:  "job",
		Column4:  pgtype.UUID{},
		Column5:  pgtype.Timestamptz{},
		Limit:    5,
	})
	if err != nil {
		t.Fatalf("list audit logs: %v", err)
	}
	if len(logs) == 0 {
		t.Fatalf("expected dead job audit log")
	}
}

func exportAudit(t *testing.T, baseURL, apiKey string) {
	t.Helper()
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/audit/export?event_type=file_ingested&entity_type=file&limit=10", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("unexpected content type")
	}
	resp.Body.Close()
}

func updatePolicy(t *testing.T, baseURL, apiKey, policyID string) {
	t.Helper()
	body := map[string]any{
		"rules_json": map[string]any{
			"block_mime_types": []string{"application/x-msdownload", "application/x-dosexec"},
			"max_size_bytes":   2048,
		},
	}
	resp := doRequest(t, baseURL, apiKey, http.MethodPatch, "/v1/policies/"+policyID, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func assertPolicyDiff(t *testing.T, baseURL, apiKey, policyID string) {
	t.Helper()
	path := "/v1/policies/" + policyID + "/versions/diff?from=1&to=2"
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, path, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var payload struct {
		Changes []struct {
			Field string `json:"field"`
		} `json:"changes"`
	}
	decodeJSON(t, resp, &payload)
	if len(payload.Changes) == 0 {
		t.Fatalf("expected diff changes")
	}
}

func rotateAPIKeyWithGrace(t *testing.T, baseURL, apiKey string, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	hash := sha256.Sum256([]byte(apiKey))
	keyHash := hex.EncodeToString(hash[:])
	current, err := st.Queries.GetAPIKeyByHash(ctx, keyHash)
	if err != nil {
		t.Fatalf("get api key: %v", err)
	}

	path := "/v1/api-keys/" + uuidFromPgtype(current.ID) + "/rotate"
	resp := doRequest(t, baseURL, apiKey, http.MethodPost, path, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	var payload struct {
		Key string `json:"key"`
	}
	decodeJSON(t, resp, &payload)
	if payload.Key == "" {
		t.Fatalf("expected rotated key")
	}

	resp = doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/files", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with old key, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doRequest(t, baseURL, payload.Key, http.MethodGet, "/v1/files", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with new key, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func listPolicies(t *testing.T, baseURL, apiKey string) {
	t.Helper()
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/policies", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func listAuditLogs(t *testing.T, baseURL, apiKey string) {
	t.Helper()
	path := "/v1/audit?event_type=file_ingested&entity_type=file&limit=10"
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, path, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func listAPIKeys(t *testing.T, baseURL, apiKey string) {
	t.Helper()
	resp := doRequest(t, baseURL, apiKey, http.MethodGet, "/v1/api-keys?status=active", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func doRequest(t *testing.T, baseURL, apiKey, method, path string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, baseURL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	req.Header.Set("X-Request-ID", "req-"+time.Now().Format("150405"))

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	return resp
}

func decodeJSON(t *testing.T, resp *http.Response, dest any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
