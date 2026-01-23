package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func uuidFromPgtype(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return uuid.UUID(value.Bytes).String()
}

func stringPtrFromText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	copy := value.String
	return &copy
}

func timeFromTimestamptz(value pgtype.Timestamptz) time.Time {
	if value.Valid {
		return value.Time
	}
	return time.Time{}
}

func timePtrFromTimestamptz(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	copy := value.Time
	return &copy
}

func uuidPtrFromPgtype(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}
	copy := uuid.UUID(value.Bytes).String()
	return &copy
}

func requestIDFromHeader(r *http.Request) pgtype.Text {
	if value := r.Header.Get("X-Request-ID"); value != "" {
		return pgtype.Text{String: value, Valid: true}
	}
	return pgtype.Text{}
}
