package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type DeadJobResponse struct {
	ID          string    `json:"id"`
	FileID      string    `json:"file_id"`
	Attempts    int32     `json:"attempts"`
	MaxAttempts int32     `json:"max_attempts"`
	LastError   *string   `json:"last_error,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DeadJobListResponse struct {
	Items      []DeadJobResponse `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

type DeadJobReplayRequest struct {
	JobIDs []string `json:"job_ids"`
}

type DeadJobReplayResponse struct {
	Requeued int `json:"requeued"`
}

func (s *Server) handleDeadJobs(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	limit := 50
	if value := r.URL.Query().Get("limit"); value != "" {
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
	if value := r.URL.Query().Get("before"); value != "" {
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

	jobs, err := s.Store.Queries.ListDeadScanJobs(r.Context(), sqlc.ListDeadScanJobsParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  before,
		Limit:    int32(limit),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list dead jobs")
		return
	}

	items := make([]DeadJobResponse, 0, len(jobs))
	for _, job := range jobs {
		items = append(items, DeadJobResponse{
			ID:          uuidFromPgtype(job.ID),
			FileID:      uuidFromPgtype(job.FileID),
			Attempts:    job.Attempts,
			MaxAttempts: job.MaxAttempts,
			LastError:   stringPtrFromText(job.LastError),
			UpdatedAt:   timeFromTimestamptz(job.UpdatedAt),
		})
	}

	response := DeadJobListResponse{Items: items}
	if len(jobs) == limit {
		last := jobs[len(jobs)-1]
		if last.UpdatedAt.Valid {
			response.NextCursor = last.UpdatedAt.Time.Format(time.RFC3339Nano)
		}
	}

	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDeadJobReplay(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	var req DeadJobReplayRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.JobIDs) == 0 {
		writeError(w, http.StatusBadRequest, "job_ids is required")
		return
	}
	limit := s.DeadJobReplayLimit
	if limit <= 0 {
		limit = 100
	}
	if len(req.JobIDs) > limit {
		writeError(w, http.StatusBadRequest, "job_ids exceeds limit")
		return
	}

	ids := make([]pgtype.UUID, 0, len(req.JobIDs))
	for _, id := range req.JobIDs {
		parsed, err := uuid.Parse(id)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid job id")
			return
		}
		ids = append(ids, pgtype.UUID{Bytes: parsed, Valid: true})
	}

	requeued, err := s.Store.Queries.RequeueDeadScanJobs(r.Context(), sqlc.RequeueDeadScanJobsParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  ids,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to requeue dead jobs")
		return
	}

	if err := s.writeReplayAudit(r, tenantID, requeued); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, DeadJobReplayResponse{Requeued: len(requeued)})
}

func (s *Server) writeReplayAudit(r *http.Request, tenantID uuid.UUID, jobs []sqlc.ScanJob) error {
	ids := make([]string, 0, len(jobs))
	entityID := pgtype.UUID{}
	for _, job := range jobs {
		ids = append(ids, uuidFromPgtype(job.ID))
		if !entityID.Valid {
			entityID = job.ID
		}
	}
	if !entityID.Valid {
		return errors.New("no jobs to audit")
	}
	encoded, err := json.Marshal(map[string]any{
		"requeued": len(jobs),
		"job_ids":  ids,
	})
	if err != nil {
		return err
	}
	_, err = s.Store.Queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   "dead_jobs_requeued",
		EntityType:  "job",
		EntityID:    entityID,
		DetailsJson: encoded,
		RequestID:   requestIDFromHeader(r),
	})
	if err != nil {
		return err
	}
	return nil
}
