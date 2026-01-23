package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"shieldly/internal/observability"
	sqlc "shieldly/internal/store/sqlc"
	"shieldly/internal/tenant"
)

const (
	tenantHeader = "X-Tenant-ID"
	apiKeyHeader = "X-API-Key"
)

func AuthMiddleware(queries *sqlc.Queries, logger *observability.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			apiKey := r.Header.Get(apiKeyHeader)
			if apiKey == "" {
				if logger != nil {
					logger.Info(r.Context(), "auth_missing_api_key", observability.Fields{"path": r.URL.Path})
				}
				writeError(w, http.StatusUnauthorized, "missing X-API-Key header")
				return
			}

			hash := sha256.Sum256([]byte(apiKey))
			keyHash := hex.EncodeToString(hash[:])

			apiKeyRow, err := queries.GetAPIKeyByHash(r.Context(), keyHash)
			if err != nil {
				if err == pgx.ErrNoRows {
					if logger != nil {
						logger.Info(r.Context(), "auth_invalid_api_key", observability.Fields{"path": r.URL.Path})
					}
					writeError(w, http.StatusUnauthorized, "invalid API key")
					return
				}
				writeError(w, http.StatusInternalServerError, "failed to validate API key")
				return
			}

			if apiKeyRow.RevokedAt.Valid {
				if logger != nil {
					logger.Info(r.Context(), "auth_revoked_api_key", observability.Fields{"path": r.URL.Path})
				}
				writeError(w, http.StatusUnauthorized, "API key revoked")
				return
			}
			if apiKeyRow.RevokeAfter.Valid && apiKeyRow.RevokeAfter.Time.Before(time.Now()) {
				if logger != nil {
					logger.Info(r.Context(), "auth_revoked_api_key", observability.Fields{"path": r.URL.Path})
				}
				writeError(w, http.StatusUnauthorized, "API key revoked")
				return
			}
			if apiKeyRow.ExpiresAt.Valid && apiKeyRow.ExpiresAt.Time.Before(time.Now()) {
				if logger != nil {
					logger.Info(r.Context(), "auth_expired_api_key", observability.Fields{"path": r.URL.Path})
				}
				writeError(w, http.StatusUnauthorized, "API key expired")
				return
			}

			if header := r.Header.Get(tenantHeader); header != "" {
				parsed, err := uuid.Parse(header)
				if err != nil {
					if logger != nil {
						logger.Info(r.Context(), "auth_invalid_tenant_header", observability.Fields{"path": r.URL.Path})
					}
					writeError(w, http.StatusBadRequest, "invalid X-Tenant-ID header")
					return
				}
				if apiKeyRow.TenantID.Bytes != parsed {
					if logger != nil {
						logger.Info(r.Context(), "auth_tenant_mismatch", observability.Fields{"path": r.URL.Path})
					}
					writeError(w, http.StatusForbidden, "tenant mismatch")
					return
				}
			}

			_ = queries.TouchAPIKeyLastUsed(r.Context(), apiKeyRow.ID)
			ctx := tenant.WithTenantID(r.Context(), uuid.UUID(apiKeyRow.TenantID.Bytes))
			ctx = tenant.WithRole(ctx, apiKeyRow.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRole(required string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role, ok := tenant.RoleFromContext(r.Context())
		if !ok || role == "" {
			writeError(w, http.StatusForbidden, "role missing")
			return
		}
		if role != required {
			writeError(w, http.StatusForbidden, "insufficient role")
			return
		}
		next(w, r)
	}
}

func RequireAnyRole(allowed []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role, ok := tenant.RoleFromContext(r.Context())
		if !ok || role == "" {
			writeError(w, http.StatusForbidden, "role missing")
			return
		}
		for _, value := range allowed {
			if role == value {
				next(w, r)
				return
			}
		}
		writeError(w, http.StatusForbidden, "insufficient role")
	}
}
