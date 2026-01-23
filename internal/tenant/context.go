package tenant

import (
	"context"

	"github.com/google/uuid"
)

type tenantKey struct{}
type roleKey struct{}

func WithTenantID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, tenantKey{}, id)
}

func IDFromContext(ctx context.Context) (uuid.UUID, bool) {
	value := ctx.Value(tenantKey{})
	if value == nil {
		return uuid.UUID{}, false
	}

	id, ok := value.(uuid.UUID)
	return id, ok
}

func WithRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, roleKey{}, role)
}

func RoleFromContext(ctx context.Context) (string, bool) {
	value := ctx.Value(roleKey{})
	if value == nil {
		return "", false
	}

	role, ok := value.(string)
	return role, ok
}
