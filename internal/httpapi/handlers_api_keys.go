package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

type APIKeyCreateRequest struct {
	Name      *string    `json:"name,omitempty"`
	Role      *string    `json:"role,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type APIKeyCreateResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name,omitempty"`
	Role        string     `json:"role"`
	Key         string     `json:"key"`
	CreatedAt   string     `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	RotatedFrom *string    `json:"rotated_from,omitempty"`
	RevokeAfter *time.Time `json:"revoke_after,omitempty"`
}

type APIKeyResponse struct {
	ID          string     `json:"id"`
	Name        *string    `json:"name,omitempty"`
	Role        string     `json:"role"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	RotatedFrom *string    `json:"rotated_from,omitempty"`
	RevokeAfter *time.Time `json:"revoke_after,omitempty"`
}

type APIKeyListResponse struct {
	Items []APIKeyResponse `json:"items"`
}

type APIKeyRotateResponse struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	RotatedFrom string     `json:"rotated_from"`
	CreatedAt   string     `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	RevokeAfter *time.Time `json:"revoke_after,omitempty"`
}

func (s *Server) handleAPIKeyList(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	status := r.URL.Query().Get("status")
	if status != "" && !validAPIKeyStatus(status) {
		writeError(w, http.StatusBadRequest, "invalid status filter")
		return
	}

	keys, err := s.Store.Queries.ListAPIKeys(r.Context(), sqlc.ListAPIKeysParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		Column2:  status,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list API keys")
		return
	}

	items := make([]APIKeyResponse, 0, len(keys))
	for _, key := range keys {
		items = append(items, apiKeyResponseFromRow(key))
	}

	writeJSON(w, http.StatusOK, APIKeyListResponse{Items: items})
}

func (s *Server) handleAPIKeyCreate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	var req APIKeyCreateRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.ExpiresAt != nil && req.ExpiresAt.UTC().Before(time.Now().UTC()) {
		writeError(w, http.StatusBadRequest, "expires_at must be in the future")
		return
	}

	role := "reader"
	if req.Role != nil && *req.Role != "" {
		role = *req.Role
	}
	if role != "admin" && role != "reader" {
		writeError(w, http.StatusBadRequest, "invalid role")
		return
	}

	var expiresAt pgtype.Timestamptz
	if req.ExpiresAt != nil {
		expiresAt = pgtype.Timestamptz{Time: req.ExpiresAt.UTC(), Valid: true}
	}

	key, err := generateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate API key")
		return
	}

	hash := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(hash[:])

	name := pgtype.Text{}
	if req.Name != nil && *req.Name != "" {
		name = pgtype.Text{String: *req.Name, Valid: true}
	}

	created, err := s.Store.Queries.CreateAPIKey(r.Context(), sqlc.CreateAPIKeyParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		KeyHash:     keyHash,
		Name:        name,
		Role:        role,
		ExpiresAt:   expiresAt,
		RotatedFrom: pgtype.UUID{},
		RevokeAfter: pgtype.Timestamptz{},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create API key")
		return
	}

	if err := s.auditAPIKeyEvent(r, tenantID, created.ID, "api_key_created", map[string]any{
		"role":       created.Role,
		"expires_at": req.ExpiresAt,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Metrics != nil {
		s.Metrics.RecordAPIKeyEvent("created")
	}

	createdAt := timeFromTimestamptz(created.CreatedAt)
	response := APIKeyCreateResponse{
		ID:          uuidFromPgtype(created.ID),
		Name:        created.Name.String,
		Role:        created.Role,
		Key:         key,
		CreatedAt:   createdAt.Format(time.RFC3339Nano),
		ExpiresAt:   timePtrFromTimestamptz(created.ExpiresAt),
		RotatedFrom: uuidPtrFromPgtype(created.RotatedFrom),
		RevokeAfter: timePtrFromTimestamptz(created.RevokeAfter),
	}

	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleAPIKeyDelete(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	keyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid API key id")
		return
	}

	if err := s.Store.Queries.RevokeAPIKey(r.Context(), sqlc.RevokeAPIKeyParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: keyID, Valid: true},
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke API key")
		return
	}

	if err := s.auditAPIKeyEvent(r, tenantID, pgtype.UUID{Bytes: keyID, Valid: true}, "api_key_revoked", nil); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Metrics != nil {
		s.Metrics.RecordAPIKeyEvent("revoked")
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAPIKeyRotate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	keyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid API key id")
		return
	}

	current, err := s.Store.Queries.GetAPIKeyByID(r.Context(), sqlc.GetAPIKeyByIDParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: keyID, Valid: true},
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "API key not found")
		return
	}

	if current.RevokedAt.Valid {
		writeError(w, http.StatusBadRequest, "API key already revoked")
		return
	}

	key, err := generateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate API key")
		return
	}

	hash := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(hash[:])

	rotated, err := s.Store.Queries.CreateAPIKey(r.Context(), sqlc.CreateAPIKeyParams{
		TenantID:    current.TenantID,
		KeyHash:     keyHash,
		Name:        current.Name,
		Role:        current.Role,
		ExpiresAt:   current.ExpiresAt,
		RotatedFrom: current.ID,
		RevokeAfter: pgtype.Timestamptz{},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create rotated key")
		return
	}

	revokeAfter := s.rotationRevokeAfter()
	if err := s.scheduleRevoke(r.Context(), current); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := s.auditAPIKeyEvent(r, tenantID, rotated.ID, "api_key_rotated", map[string]any{
		"rotated_from": uuidFromPgtype(current.ID),
		"revoke_after": revokeAfter,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Metrics != nil {
		s.Metrics.RecordAPIKeyEvent("rotated")
	}

	createdAt := timeFromTimestamptz(rotated.CreatedAt)
	writeJSON(w, http.StatusCreated, APIKeyRotateResponse{
		ID:          uuidFromPgtype(rotated.ID),
		Key:         key,
		RotatedFrom: uuidFromPgtype(current.ID),
		CreatedAt:   createdAt.Format(time.RFC3339Nano),
		ExpiresAt:   timePtrFromTimestamptz(rotated.ExpiresAt),
		RevokeAfter: timePtrFromTimestamptz(rotated.RevokeAfter),
	})
}

func (s *Server) auditAPIKeyEvent(r *http.Request, tenantID uuid.UUID, keyID pgtype.UUID, event string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return errors.New("failed to serialize audit details")
	}

	_, err = s.Store.Queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   event,
		EntityType:  "api_key",
		EntityID:    keyID,
		DetailsJson: encoded,
		RequestID:   requestIDFromHeader(r),
	})
	if err != nil {
		return errors.New("failed to write audit log")
	}
	return nil
}

func (s *Server) rotationRevokeAfter() *time.Time {
	grace := s.Store.Config.APIKeyRotationGrace
	if grace <= 0 {
		return nil
	}
	value := time.Now().Add(grace)
	return &value
}

func (s *Server) scheduleRevoke(ctx context.Context, key sqlc.ApiKey) error {
	grace := s.Store.Config.APIKeyRotationGrace
	if grace <= 0 {
		if err := s.Store.Queries.RevokeAPIKey(ctx, sqlc.RevokeAPIKeyParams{
			TenantID: key.TenantID,
			ID:       key.ID,
		}); err != nil {
			return errors.New("failed to revoke old key")
		}
		return nil
	}

	if err := s.Store.Queries.ScheduleAPIKeyRevoke(ctx, sqlc.ScheduleAPIKeyRevokeParams{
		TenantID:    key.TenantID,
		ID:          key.ID,
		RevokeAfter: pgtype.Timestamptz{Time: time.Now().Add(grace), Valid: true},
	}); err != nil {
		return errors.New("failed to schedule key revoke")
	}
	return nil
}

func apiKeyResponseFromRow(row sqlc.ListAPIKeysRow) APIKeyResponse {
	createdAt := timeFromTimestamptz(row.CreatedAt)
	lastUsed := timePtrFromTimestamptz(row.LastUsedAt)
	expiresAt := timePtrFromTimestamptz(row.ExpiresAt)
	revokedAt := timePtrFromTimestamptz(row.RevokedAt)
	rotatedFrom := uuidPtrFromPgtype(row.RotatedFrom)
	revokeAfter := timePtrFromTimestamptz(row.RevokeAfter)
	return APIKeyResponse{
		ID:          uuidFromPgtype(row.ID),
		Name:        stringPtrFromText(row.Name),
		Role:        row.Role,
		CreatedAt:   createdAt,
		LastUsedAt:  lastUsed,
		ExpiresAt:   expiresAt,
		RevokedAt:   revokedAt,
		RotatedFrom: rotatedFrom,
		RevokeAfter: revokeAfter,
	}
}

func generateAPIKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func validAPIKeyStatus(status string) bool {
	switch status {
	case "active", "expired", "revoked":
		return true
	default:
		return false
	}
}
