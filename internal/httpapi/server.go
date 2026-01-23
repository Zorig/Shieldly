package httpapi

import (
	"encoding/json"
	"log"
	"net/http"

	"shieldly/internal/observability"
	"shieldly/internal/store"
)

type Server struct {
	Store                *store.Store
	Logger               *log.Logger
	Metrics              *observability.Metrics
	ObsLogger            *observability.Logger
	RateLimiter          *RateLimiter
	DeadJobReplayLimit   int
	ExportRateLimiter    *RateLimiter
	AuditExportAdminOnly bool
	IngestRateLimiter    *RateLimiter
}

func NewServer(store *store.Store, logger *log.Logger, metrics *observability.Metrics, obsLogger *observability.Logger, rateLimiter *RateLimiter, exportLimiter *RateLimiter, ingestLimiter *RateLimiter, deadJobReplayLimit int, auditExportAdminOnly bool) *Server {
	return &Server{
		Store:                store,
		Logger:               logger,
		Metrics:              metrics,
		ObsLogger:            obsLogger,
		RateLimiter:          rateLimiter,
		ExportRateLimiter:    exportLimiter,
		IngestRateLimiter:    ingestLimiter,
		DeadJobReplayLimit:   deadJobReplayLimit,
		AuditExportAdminOnly: auditExportAdminOnly,
	}
}

func (s *Server) Routes() http.Handler {
	apiMux := http.NewServeMux()
	if s.IngestRateLimiter != nil {
		apiMux.HandleFunc("POST /v1/files", s.wrapWithRateLimiter(s.IngestRateLimiter, s.handleFileIngest))
	} else {
		apiMux.HandleFunc("POST /v1/files", s.handleFileIngest)
	}
	apiMux.HandleFunc("GET /v1/files", s.handleFileList)
	apiMux.HandleFunc("GET /v1/files/{id}", s.handleFileGet)
	apiMux.HandleFunc("GET /v1/audit", RequireAnyRole([]string{"admin", "reader"}, s.handleAuditList))
	exportHandler := s.handleAuditExport
	if s.ExportRateLimiter != nil {
		exportHandler = s.wrapWithRateLimiter(s.ExportRateLimiter, exportHandler)
	}
	if s.AuditExportAdminOnly {
		apiMux.HandleFunc("GET /v1/audit/export", RequireRole("admin", exportHandler))
	} else {
		apiMux.HandleFunc("GET /v1/audit/export", RequireAnyRole([]string{"admin", "reader"}, exportHandler))
	}
	apiMux.HandleFunc("GET /v1/policies", s.handlePolicyList)
	apiMux.HandleFunc("GET /v1/policies/{id}/versions", s.handlePolicyVersions)
	apiMux.HandleFunc("GET /v1/policies/{id}/versions/diff", s.handlePolicyVersionDiff)
	apiMux.HandleFunc("POST /v1/policies", RequireRole("admin", s.handlePolicyCreate))
	apiMux.HandleFunc("PATCH /v1/policies/{id}", RequireRole("admin", s.handlePolicyUpdate))
	apiMux.HandleFunc("DELETE /v1/policies/{id}", RequireRole("admin", s.handlePolicyDelete))
	apiMux.HandleFunc("GET /v1/api-keys", RequireRole("admin", s.handleAPIKeyList))
	apiMux.HandleFunc("POST /v1/api-keys", RequireRole("admin", s.handleAPIKeyCreate))
	apiMux.HandleFunc("DELETE /v1/api-keys/{id}", RequireRole("admin", s.handleAPIKeyDelete))
	apiMux.HandleFunc("POST /v1/api-keys/{id}/rotate", RequireRole("admin", s.handleAPIKeyRotate))
	apiMux.HandleFunc("GET /v1/jobs/dead", RequireRole("admin", s.handleDeadJobs))
	apiMux.HandleFunc("POST /v1/jobs/dead/replay", RequireRole("admin", s.handleDeadJobReplay))
	apiMux.HandleFunc("GET /v1/tenant", RequireAnyRole([]string{"admin", "reader"}, s.handleTenantGet))
	apiMux.HandleFunc("PATCH /v1/tenant", RequireRole("admin", s.handleTenantUpdate))

	apiHandler := AuthMiddleware(s.Store.Queries, s.ObsLogger)(apiMux)
	apiHandler = observability.RequestIDMiddleware(apiHandler)
	if s.RateLimiter != nil {
		apiHandler = s.RateLimiter.Middleware(apiHandler)
	}
	if s.Metrics != nil {
		apiHandler = s.Metrics.Middleware(apiHandler)
	}
	if s.ObsLogger != nil {
		apiHandler = observability.LoggingMiddleware(apiHandler, s.ObsLogger)
	}

	root := http.NewServeMux()
	root.Handle("/v1/", apiHandler)
	root.HandleFunc("GET /healthz", s.handleHealth)
	if s.Metrics != nil {
		root.Handle("GET /metrics", s.Metrics.Handler())
	}

	return root
}

func (s *Server) wrapWithRateLimiter(limiter *RateLimiter, handler http.HandlerFunc) http.HandlerFunc {
	if limiter == nil {
		return handler
	}
	return func(w http.ResponseWriter, r *http.Request) {
		limiter.Middleware(http.HandlerFunc(handler)).ServeHTTP(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	requestID := w.Header().Get("X-Request-ID")
	writeJSON(w, status, map[string]string{
		"error":      message,
		"error_code": errorCodeForStatus(status),
		"request_id": requestID,
	})
}

func errorCodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusTooManyRequests:
		return "rate_limited"
	default:
		if status >= 500 {
			return "internal"
		}
		return "error"
	}
}
