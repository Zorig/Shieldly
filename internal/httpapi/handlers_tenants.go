package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type TenantResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	MaxFilesPerDay *int32 `json:"max_files_per_day,omitempty"`
	MaxBytesPerDay *int64 `json:"max_bytes_per_day,omitempty"`
}

type TenantUpdateRequest struct {
	MaxFilesPerDay *int32 `json:"max_files_per_day,omitempty"`
	MaxBytesPerDay *int64 `json:"max_bytes_per_day,omitempty"`
}

func (s *Server) handleTenantGet(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	row, err := s.Store.Queries.GetTenantByID(r.Context(), pgtype.UUID{Bytes: tenantID, Valid: true})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tenant")
		return
	}

	writeJSON(w, http.StatusOK, tenantResponseFromRow(row))
}

func (s *Server) handleTenantUpdate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	var req TenantUpdateRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.MaxFilesPerDay != nil && *req.MaxFilesPerDay <= 0 {
		writeError(w, http.StatusBadRequest, "max_files_per_day must be > 0")
		return
	}
	if req.MaxBytesPerDay != nil && *req.MaxBytesPerDay <= 0 {
		writeError(w, http.StatusBadRequest, "max_bytes_per_day must be > 0")
		return
	}

	current, err := s.Store.Queries.GetTenantByID(r.Context(), pgtype.UUID{Bytes: tenantID, Valid: true})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tenant")
		return
	}

	files := current.MaxFilesPerDay
	if req.MaxFilesPerDay != nil {
		files = pgtype.Int4{Int32: *req.MaxFilesPerDay, Valid: true}
	}
	bytes := current.MaxBytesPerDay
	if req.MaxBytesPerDay != nil {
		bytes = pgtype.Int8{Int64: *req.MaxBytesPerDay, Valid: true}
	}

	updated, err := s.Store.Queries.UpdateTenantQuotas(r.Context(), sqlc.UpdateTenantQuotasParams{
		ID:             pgtype.UUID{Bytes: tenantID, Valid: true},
		MaxFilesPerDay: files,
		MaxBytesPerDay: bytes,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update tenant quotas")
		return
	}

	details, err := json.Marshal(map[string]any{
		"max_files_per_day": updated.MaxFilesPerDay.Int32,
		"max_bytes_per_day": updated.MaxBytesPerDay.Int64,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize audit details")
		return
	}
	if _, err := s.Store.Queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   "tenant_quota_updated",
		EntityType:  "tenant",
		EntityID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		DetailsJson: details,
		RequestID:   requestIDFromHeader(r),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write audit log")
		return
	}

	if s.Metrics != nil {
		cutoff := time.Now().Add(-24 * time.Hour)
		counts, err := s.Store.Queries.CountFilesSince(r.Context(), sqlc.CountFilesSinceParams{
			TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
			CreatedAt: pgtype.Timestamptz{Time: cutoff, Valid: true},
		})
		if err == nil {
			s.Metrics.SetTenantQuotaUsage(
				tenantID.String(),
				counts.FileCount,
				counts.TotalBytes,
				int32PtrFromPgtype(updated.MaxFilesPerDay),
				int64PtrFromPgtype(updated.MaxBytesPerDay),
			)
		}
	}

	writeJSON(w, http.StatusOK, tenantResponseFromRow(updated))
}

func tenantResponseFromRow(row sqlc.Tenant) TenantResponse {
	return TenantResponse{
		ID:             uuidFromPgtype(row.ID),
		Name:           row.Name,
		MaxFilesPerDay: int32PtrFromPgtype(row.MaxFilesPerDay),
		MaxBytesPerDay: int64PtrFromPgtype(row.MaxBytesPerDay),
	}
}

func int32PtrFromPgtype(value pgtype.Int4) *int32 {
	if !value.Valid {
		return nil
	}
	copy := value.Int32
	return &copy
}

func int64PtrFromPgtype(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	copy := value.Int64
	return &copy
}
