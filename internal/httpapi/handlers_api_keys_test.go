package httpapi

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	sqlc "shieldly/internal/store/sqlc"
)

func TestAPIKeyResponseMapping(t *testing.T) {
	row := mockAPIKeyRow()
	resp := apiKeyResponseFromRow(row)
	if resp.ID == "" {
		t.Fatalf("expected id to be set")
	}
	if resp.ExpiresAt == nil {
		t.Fatalf("expected expires_at to be set")
	}
}

func mockAPIKeyRow() sqlc.ListAPIKeysRow {
	return sqlc.ListAPIKeysRow{
		ID:          pgtype.UUID{Bytes: uuidMust("11111111-1111-1111-1111-111111111111"), Valid: true},
		Name:        pgtype.Text{String: "test", Valid: true},
		Role:        "admin",
		CreatedAt:   pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		LastUsedAt:  pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
		RevokedAt:   pgtype.Timestamptz{},
		RotatedFrom: pgtype.UUID{Valid: false},
	}
}

func uuidMust(value string) [16]byte {
	parsed, err := uuid.Parse(value)
	if err != nil {
		panic(err)
	}
	return parsed
}
