package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type AuditLogResponse struct {
	ID         string          `json:"id"`
	EventTime  time.Time       `json:"event_time"`
	Actor      string          `json:"actor"`
	EventType  string          `json:"event_type"`
	EntityType string          `json:"entity_type"`
	EntityID   string          `json:"entity_id"`
	Details    json.RawMessage `json:"details"`
	RequestID  *string         `json:"request_id,omitempty"`
}

type AuditListResponse struct {
	Items      []AuditLogResponse `json:"items"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type AuditExportRow struct {
	ID         string          `json:"id"`
	EventTime  time.Time       `json:"event_time"`
	Actor      string          `json:"actor"`
	EventType  string          `json:"event_type"`
	EntityType string          `json:"entity_type"`
	EntityID   string          `json:"entity_id"`
	Details    json.RawMessage `json:"details"`
	RequestID  *string         `json:"request_id,omitempty"`
}

func (s *Server) handleAuditList(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	filters, limit, err := parseAuditFilters(r, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	logs, err := s.Store.Queries.ListAuditLogs(r.Context(), sqlc.ListAuditLogsParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  filters.EventType,
		Column3:  filters.EntityType,
		Column4:  filters.EntityID,
		Column5:  filters.Before,
		Limit:    int32(limit),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list audit logs")
		return
	}

	items := make([]AuditLogResponse, 0, len(logs))
	for _, logRow := range logs {
		items = append(items, AuditLogResponse{
			ID:         uuidFromPgtype(logRow.ID),
			EventTime:  timeFromTimestamptz(logRow.EventTime),
			Actor:      logRow.Actor,
			EventType:  logRow.EventType,
			EntityType: logRow.EntityType,
			EntityID:   uuidFromPgtype(logRow.EntityID),
			Details:    json.RawMessage(logRow.DetailsJson),
			RequestID:  stringPtrFromText(logRow.RequestID),
		})
	}

	response := AuditListResponse{Items: items}
	if len(logs) == limit {
		last := logs[len(logs)-1]
		if last.EventTime.Valid {
			response.NextCursor = last.EventTime.Time.Format(time.RFC3339Nano)
		}
	}

	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	filters, limit, err := parseAuditFilters(r, 2000)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	logs, err := s.Store.Queries.ListAuditLogs(r.Context(), sqlc.ListAuditLogsParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  filters.EventType,
		Column3:  filters.EntityType,
		Column4:  filters.EntityID,
		Column5:  filters.Before,
		Limit:    int32(limit),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export audit logs")
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", "attachment; filename=shieldly-audit-export.ndjson")
	encoder := json.NewEncoder(w)
	for _, logRow := range logs {
		if err := encoder.Encode(AuditExportRow{
			ID:         uuidFromPgtype(logRow.ID),
			EventTime:  timeFromTimestamptz(logRow.EventTime),
			Actor:      logRow.Actor,
			EventType:  logRow.EventType,
			EntityType: logRow.EntityType,
			EntityID:   uuidFromPgtype(logRow.EntityID),
			Details:    json.RawMessage(logRow.DetailsJson),
			RequestID:  stringPtrFromText(logRow.RequestID),
		}); err != nil {
			return
		}
	}
}

type auditFilters struct {
	EventType  string
	EntityType string
	EntityID   pgtype.UUID
	Before     pgtype.Timestamptz
}

func parseAuditFilters(r *http.Request, maxLimit int) (auditFilters, int, error) {
	query := r.URL.Query()
	limit := 100
	if value := query.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return auditFilters{}, 0, errInvalid("limit")
		}
		if parsed > maxLimit {
			parsed = maxLimit
		}
		limit = parsed
	}

	entityID := pgtype.UUID{}
	if value := query.Get("entity_id"); value != "" {
		parsed, err := uuid.Parse(value)
		if err != nil {
			return auditFilters{}, 0, errInvalid("entity_id")
		}
		entityID = pgtype.UUID{Bytes: parsed, Valid: true}
	}

	var before pgtype.Timestamptz
	if value := query.Get("before"); value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, value)
		}
		if err != nil {
			return auditFilters{}, 0, errInvalid("before")
		}
		before = pgtype.Timestamptz{Time: parsed, Valid: true}
	}

	return auditFilters{
		EventType:  query.Get("event_type"),
		EntityType: query.Get("entity_type"),
		EntityID:   entityID,
		Before:     before,
	}, limit, nil
}

func errInvalid(field string) error {
	return &badRequestError{message: "invalid " + field}
}

type badRequestError struct {
	message string
}

func (e *badRequestError) Error() string {
	return e.message
}
