package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type FileIngestRequest struct {
	ContentHash string  `json:"content_hash"`
	Filename    string  `json:"filename"`
	MimeType    string  `json:"mime_type"`
	SizeBytes   int64   `json:"size_bytes"`
	Source      *string `json:"source,omitempty"`
}

type FileIngestResponse struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Created bool   `json:"created"`
}

type FileResponse struct {
	ID             string    `json:"id"`
	ContentHash    string    `json:"content_hash"`
	Filename       string    `json:"filename"`
	MimeType       string    `json:"mime_type"`
	SizeBytes      int64     `json:"size_bytes"`
	Source         *string   `json:"source,omitempty"`
	Status         string    `json:"status"`
	Decision       *string   `json:"decision,omitempty"`
	DecisionReason *string   `json:"decision_reason,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type FileListResponse struct {
	Items      []FileResponse `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (s *Server) handleFileIngest(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	if err := s.enforceTenantQuotas(r.Context(), tenantID); err != nil {
		writeError(w, http.StatusTooManyRequests, err.Error())
		return
	}

	var req FileIngestRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := validateFileIngest(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := s.Store.Pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() {
		_ = tx.Rollback(r.Context())
	}()

	queries := sqlc.New(tx)
	tenantUUID := pgtype.UUID{Bytes: tenantID, Valid: true}
	source := pgtype.Text{}
	if req.Source != nil && *req.Source != "" {
		source = pgtype.Text{String: *req.Source, Valid: true}
	}

	fileRow, err := queries.UpsertFile(r.Context(), sqlc.UpsertFileParams{
		TenantID:    tenantUUID,
		ContentHash: req.ContentHash,
		Filename:    req.Filename,
		MimeType:    req.MimeType,
		SizeBytes:   req.SizeBytes,
		Source:      source,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to upsert file")
		return
	}

	if err := queries.EnsureScanJob(r.Context(), sqlc.EnsureScanJobParams{
		TenantID: tenantUUID,
		FileID:   fileRow.ID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to enqueue scan job")
		return
	}

	details, err := json.Marshal(map[string]any{
		"content_hash": req.ContentHash,
		"filename":     req.Filename,
		"mime_type":    req.MimeType,
		"size_bytes":   req.SizeBytes,
		"source":       req.Source,
		"status":       fileRow.Status,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize audit details")
		return
	}

	requestID := pgtype.Text{}
	if value := r.Header.Get("X-Request-ID"); value != "" {
		requestID = pgtype.Text{String: value, Valid: true}
	}

	if _, err := queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    tenantUUID,
		Actor:       "api",
		EventType:   "file_ingested",
		EntityType:  "file",
		EntityID:    fileRow.ID,
		DetailsJson: details,
		RequestID:   requestID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write audit log")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit transaction")
		return
	}

	status := http.StatusOK
	if fileRow.Created {
		status = http.StatusCreated
	}

	writeJSON(w, status, FileIngestResponse{
		ID:      uuidFromPgtype(fileRow.ID),
		Status:  fileRow.Status,
		Created: fileRow.Created,
	})
}

func (s *Server) enforceTenantQuotas(ctx context.Context, tenantID uuid.UUID) error {
	tenantRow, err := s.Store.Queries.GetTenantByID(ctx, pgtype.UUID{Bytes: tenantID, Valid: true})
	if err != nil {
		return errors.New("tenant not found")
	}

	if !tenantRow.MaxFilesPerDay.Valid && !tenantRow.MaxBytesPerDay.Valid {
		return nil
	}

	cutoff := time.Now().Add(-24 * time.Hour)
	counts, err := s.Store.Queries.CountFilesSince(ctx, sqlc.CountFilesSinceParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		CreatedAt: pgtype.Timestamptz{Time: cutoff, Valid: true},
	})
	if err != nil {
		return errors.New("failed to enforce tenant quota")
	}

	if tenantRow.MaxFilesPerDay.Valid && counts.FileCount >= int64(tenantRow.MaxFilesPerDay.Int32) {
		if s.Metrics != nil {
			s.Metrics.RecordTenantQuotaExceeded(tenantID.String(), "files")
		}
		return errors.New("tenant daily file quota exceeded")
	}
	if tenantRow.MaxBytesPerDay.Valid && counts.TotalBytes >= tenantRow.MaxBytesPerDay.Int64 {
		if s.Metrics != nil {
			s.Metrics.RecordTenantQuotaExceeded(tenantID.String(), "bytes")
		}
		return errors.New("tenant daily bytes quota exceeded")
	}

	if s.Metrics != nil {
		s.Metrics.SetTenantQuotaUsage(
			tenantID.String(),
			counts.FileCount,
			counts.TotalBytes,
			int32PtrFromPgtype(tenantRow.MaxFilesPerDay),
			int64PtrFromPgtype(tenantRow.MaxBytesPerDay),
		)
	}
	return nil
}

func (s *Server) handleFileGet(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid file id")
		return
	}

	file, err := s.Store.Queries.GetFileByID(r.Context(), sqlc.GetFileByIDParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: id, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "file not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load file")
		return
	}

	writeJSON(w, http.StatusOK, fileResponseFromRow(file))
}

func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	query := r.URL.Query()
	status := query.Get("status")
	if status != "" && !validFileStatus(status) {
		writeError(w, http.StatusBadRequest, "invalid status filter")
		return
	}

	limit := 50
	if value := query.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		if parsed > 200 {
			parsed = 200
		}
		limit = parsed
	}

	var before pgtype.Timestamptz
	if value := query.Get("before"); value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, value)
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid before cursor")
			return
		}
		before = pgtype.Timestamptz{Time: parsed, Valid: true}
	}

	files, err := s.Store.Queries.ListFiles(r.Context(), sqlc.ListFilesParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  status,
		Column3:  before,
		Limit:    int32(limit),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list files")
		return
	}

	items := make([]FileResponse, 0, len(files))
	for _, file := range files {
		items = append(items, fileResponseFromRow(file))
	}

	response := FileListResponse{Items: items}
	if len(files) == limit {
		last := files[len(files)-1]
		if last.CreatedAt.Valid {
			response.NextCursor = last.CreatedAt.Time.Format(time.RFC3339Nano)
		}
	}

	writeJSON(w, http.StatusOK, response)
}

func validateFileIngest(req FileIngestRequest) error {
	if req.ContentHash == "" {
		return errors.New("content_hash is required")
	}
	if req.Filename == "" {
		return errors.New("filename is required")
	}
	if req.MimeType == "" {
		return errors.New("mime_type is required")
	}
	if req.SizeBytes < 0 {
		return errors.New("size_bytes must be >= 0")
	}
	return nil
}

func validFileStatus(status string) bool {
	switch status {
	case "pending", "scanning", "allowed", "blocked", "error":
		return true
	default:
		return false
	}
}

func fileResponseFromRow(file sqlc.File) FileResponse {
	return FileResponse{
		ID:             uuidFromPgtype(file.ID),
		ContentHash:    file.ContentHash,
		Filename:       file.Filename,
		MimeType:       file.MimeType,
		SizeBytes:      file.SizeBytes,
		Source:         stringPtrFromText(file.Source),
		Status:         file.Status,
		Decision:       stringPtrFromText(file.Decision),
		DecisionReason: stringPtrFromText(file.DecisionReason),
		CreatedAt:      timeFromTimestamptz(file.CreatedAt),
		UpdatedAt:      timeFromTimestamptz(file.UpdatedAt),
	}
}
