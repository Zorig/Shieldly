package audit

import (
	"testing"
	"time"
)

func TestRetentionCutoffDisabled(t *testing.T) {
	_, ok := retentionCutoff(time.Now(), 0)
	if ok {
		t.Fatalf("expected retention to be disabled")
	}
}

func TestRetentionCutoffEnabled(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cutoff, ok := retentionCutoff(now, 24*time.Hour)
	if !ok {
		t.Fatalf("expected retention to be enabled")
	}
	if !cutoff.Equal(now.Add(-24 * time.Hour)) {
		t.Fatalf("unexpected cutoff %s", cutoff)
	}
}
