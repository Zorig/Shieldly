package httpapi

import (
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

type PolicyRequest struct {
	Name    *string         `json:"name,omitempty"`
	Enabled *bool           `json:"enabled,omitempty"`
	Rules   json.RawMessage `json:"rules_json,omitempty"`
}

type PolicyResponse struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Enabled   bool            `json:"enabled"`
	Rules     json.RawMessage `json:"rules_json"`
	Version   int32           `json:"version"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
}

type PolicyListResponse struct {
	Items []PolicyResponse `json:"items"`
}

type PolicyVersionResponse struct {
	Version   int32           `json:"version"`
	Name      string          `json:"name"`
	Enabled   bool            `json:"enabled"`
	Rules     json.RawMessage `json:"rules_json"`
	CreatedAt string          `json:"created_at"`
}

type PolicyVersionListResponse struct {
	Items []PolicyVersionResponse `json:"items"`
}

type PolicyVersionDiffResponse struct {
	From    int32                 `json:"from"`
	To      int32                 `json:"to"`
	Changes []PolicyVersionChange `json:"changes"`
}

type PolicyVersionChange struct {
	Field string      `json:"field"`
	From  interface{} `json:"from"`
	To    interface{} `json:"to"`
}

func (s *Server) handlePolicyList(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	policies, err := s.Store.Queries.ListPolicies(r.Context(), pgtype.UUID{Bytes: tenantID, Valid: true})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list policies")
		return
	}

	items := make([]PolicyResponse, 0, len(policies))
	for _, policy := range policies {
		items = append(items, policyResponseFromRow(policy))
	}

	writeJSON(w, http.StatusOK, PolicyListResponse{Items: items})
}

func (s *Server) handlePolicyCreate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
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

	var req PolicyRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	name, err := requiredString(req.Name, "name")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rules := rulesPayload(req.Rules)
	if !json.Valid(rules) {
		writeError(w, http.StatusBadRequest, "rules_json must be valid JSON")
		return
	}

	queries := sqlc.New(tx)
	policy, err := queries.CreatePolicy(r.Context(), sqlc.CreatePolicyParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		Name:      name,
		Enabled:   enabled,
		RulesJson: rules,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create policy")
		return
	}

	if _, err := queries.InsertPolicyVersion(r.Context(), sqlc.InsertPolicyVersionParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		PolicyID:  policy.ID,
		Version:   policy.CurrentVersion,
		Name:      policy.Name,
		Enabled:   policy.Enabled,
		RulesJson: policy.RulesJson,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create policy version")
		return
	}

	details, err := json.Marshal(map[string]any{
		"name":    policy.Name,
		"enabled": policy.Enabled,
		"version": policy.CurrentVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize audit details")
		return
	}

	if _, err := queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   "policy_created",
		EntityType:  "policy",
		EntityID:    policy.ID,
		DetailsJson: details,
		RequestID:   requestIDFromHeader(r),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write audit log")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit transaction")
		return
	}

	writeJSON(w, http.StatusCreated, policyResponseFromRow(policy))
}

func (s *Server) handlePolicyUpdate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	policyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid policy id")
		return
	}

	var req PolicyRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.Name == nil && req.Enabled == nil && req.Rules == nil {
		writeError(w, http.StatusBadRequest, "no fields provided")
		return
	}

	if req.Name != nil && *req.Name == "" {
		writeError(w, http.StatusBadRequest, "name cannot be empty")
		return
	}

	if req.Rules != nil && !json.Valid(req.Rules) {
		writeError(w, http.StatusBadRequest, "rules_json must be valid JSON")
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
	current, err := queries.GetPolicyByID(r.Context(), sqlc.GetPolicyByIDParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: policyID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "policy not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load policy")
		return
	}

	name := current.Name
	if req.Name != nil {
		name = *req.Name
	}
	if name == "" {
		writeError(w, http.StatusBadRequest, "name cannot be empty")
		return
	}

	enabled := current.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rules := current.RulesJson
	if req.Rules != nil {
		rules = req.Rules
	}

	policy, err := queries.UpdatePolicy(r.Context(), sqlc.UpdatePolicyParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:        pgtype.UUID{Bytes: policyID, Valid: true},
		Name:      name,
		Enabled:   enabled,
		RulesJson: rules,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update policy")
		return
	}

	if _, err := queries.InsertPolicyVersion(r.Context(), sqlc.InsertPolicyVersionParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		PolicyID:  policy.ID,
		Version:   policy.CurrentVersion,
		Name:      policy.Name,
		Enabled:   policy.Enabled,
		RulesJson: policy.RulesJson,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create policy version")
		return
	}

	details, err := json.Marshal(map[string]any{
		"name":    policy.Name,
		"enabled": policy.Enabled,
		"version": policy.CurrentVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize audit details")
		return
	}

	if _, err := queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   "policy_updated",
		EntityType:  "policy",
		EntityID:    policy.ID,
		DetailsJson: details,
		RequestID:   requestIDFromHeader(r),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write audit log")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit transaction")
		return
	}

	writeJSON(w, http.StatusOK, policyResponseFromRow(policy))
}

func (s *Server) handlePolicyDelete(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	policyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid policy id")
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
	policy, err := queries.GetPolicyByID(r.Context(), sqlc.GetPolicyByIDParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: policyID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "policy not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load policy")
		return
	}

	if err := queries.DeletePolicy(r.Context(), sqlc.DeletePolicyParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		ID:       pgtype.UUID{Bytes: policyID, Valid: true},
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete policy")
		return
	}

	details, err := json.Marshal(map[string]any{
		"name":    policy.Name,
		"enabled": policy.Enabled,
		"version": policy.CurrentVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to serialize audit details")
		return
	}

	if _, err := queries.InsertAuditLog(r.Context(), sqlc.InsertAuditLogParams{
		TenantID:    pgtype.UUID{Bytes: tenantID, Valid: true},
		Actor:       "api",
		EventType:   "policy_deleted",
		EntityType:  "policy",
		EntityID:    policy.ID,
		DetailsJson: details,
		RequestID:   requestIDFromHeader(r),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write audit log")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit transaction")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePolicyVersions(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	policyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid policy id")
		return
	}

	versions, err := s.Store.Queries.ListPolicyVersions(r.Context(), sqlc.ListPolicyVersionsParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		PolicyID: pgtype.UUID{Bytes: policyID, Valid: true},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list policy versions")
		return
	}

	items := make([]PolicyVersionResponse, 0, len(versions))
	for _, version := range versions {
		createdAt := timeFromTimestamptz(version.CreatedAt)
		items = append(items, PolicyVersionResponse{
			Version:   version.Version,
			Name:      version.Name,
			Enabled:   version.Enabled,
			Rules:     json.RawMessage(version.RulesJson),
			CreatedAt: createdAt.Format(time.RFC3339Nano),
		})
	}

	writeJSON(w, http.StatusOK, PolicyVersionListResponse{Items: items})
}

func (s *Server) handlePolicyVersionDiff(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenant.IDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "tenant context missing")
		return
	}

	policyID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid policy id")
		return
	}

	fromVersion, toVersion, err := parseVersionDiffParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.Store.Queries.GetPolicyVersion(r.Context(), sqlc.GetPolicyVersionParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		PolicyID: pgtype.UUID{Bytes: policyID, Valid: true},
		Version:  fromVersion,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "from version not found")
		return
	}

	to, err := s.Store.Queries.GetPolicyVersion(r.Context(), sqlc.GetPolicyVersionParams{
		TenantID: pgtype.UUID{Bytes: tenantID, Valid: true},
		PolicyID: pgtype.UUID{Bytes: policyID, Valid: true},
		Version:  toVersion,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "to version not found")
		return
	}

	changes := diffPolicyVersions(from, to)
	writeJSON(w, http.StatusOK, PolicyVersionDiffResponse{
		From:    fromVersion,
		To:      toVersion,
		Changes: changes,
	})
}

func policyResponseFromRow(policy sqlc.Policy) PolicyResponse {
	createdAt := timeFromTimestamptz(policy.CreatedAt)
	updatedAt := timeFromTimestamptz(policy.UpdatedAt)
	return PolicyResponse{
		ID:        uuidFromPgtype(policy.ID),
		Name:      policy.Name,
		Enabled:   policy.Enabled,
		Rules:     json.RawMessage(policy.RulesJson),
		Version:   policy.CurrentVersion,
		CreatedAt: createdAt.Format(time.RFC3339Nano),
		UpdatedAt: updatedAt.Format(time.RFC3339Nano),
	}
}

func parseVersionDiffParams(r *http.Request) (int32, int32, error) {
	query := r.URL.Query()
	fromValue := query.Get("from")
	toValue := query.Get("to")
	if fromValue == "" || toValue == "" {
		return 0, 0, errors.New("from and to query parameters are required")
	}

	fromParsed, err := parseInt32(fromValue)
	if err != nil {
		return 0, 0, errors.New("invalid from version")
	}
	toParsed, err := parseInt32(toValue)
	if err != nil {
		return 0, 0, errors.New("invalid to version")
	}

	return fromParsed, toParsed, nil
}

func parseInt32(value string) (int32, error) {
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(parsed), nil
}

func diffPolicyVersions(from sqlc.PolicyVersion, to sqlc.PolicyVersion) []PolicyVersionChange {
	changes := make([]PolicyVersionChange, 0)
	if from.Name != to.Name {
		changes = append(changes, PolicyVersionChange{Field: "name", From: from.Name, To: to.Name})
	}
	if from.Enabled != to.Enabled {
		changes = append(changes, PolicyVersionChange{Field: "enabled", From: from.Enabled, To: to.Enabled})
	}

	changes = append(changes, diffJSONFields("rules", from.RulesJson, to.RulesJson)...)
	return changes
}

func diffJSONFields(prefix string, fromRaw []byte, toRaw []byte) []PolicyVersionChange {
	fromMap := map[string]interface{}{}
	toMap := map[string]interface{}{}
	_ = json.Unmarshal(fromRaw, &fromMap)
	_ = json.Unmarshal(toRaw, &toMap)

	changes := make([]PolicyVersionChange, 0)
	visited := map[string]struct{}{}
	for key, fromValue := range fromMap {
		visited[key] = struct{}{}
		toValue, ok := toMap[key]
		if !ok {
			changes = append(changes, PolicyVersionChange{Field: prefix + "." + key, From: fromValue, To: nil})
			continue
		}
		if !jsonValuesEqual(fromValue, toValue) {
			changes = append(changes, PolicyVersionChange{Field: prefix + "." + key, From: fromValue, To: toValue})
		}
	}
	for key, toValue := range toMap {
		if _, ok := visited[key]; ok {
			continue
		}
		changes = append(changes, PolicyVersionChange{Field: prefix + "." + key, From: nil, To: toValue})
	}
	return changes
}

func jsonValuesEqual(a interface{}, b interface{}) bool {
	return normalizeJSONValue(a) == normalizeJSONValue(b)
}

func normalizeJSONValue(value interface{}) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func requiredString(value *string, field string) (string, error) {
	if value == nil || *value == "" {
		return "", errors.New(field + " is required")
	}
	return *value, nil
}

func rulesPayload(value json.RawMessage) []byte {
	if value == nil {
		return []byte("{}")
	}
	return value
}
