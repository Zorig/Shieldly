package worker

import (
	"testing"

	"shieldly/internal/policy"
	sqlc "shieldly/internal/store/sqlc"
)

func TestEvaluateDecision_DefaultAllow(t *testing.T) {
	file := sqlc.File{
		Filename:  "report.pdf",
		MimeType:  "application/pdf",
		SizeBytes: 123,
	}

	decision := evaluateDecision(nil, file, nil)
	if decision.Action != "allow" {
		t.Fatalf("expected allow, got %s", decision.Action)
	}
}

func TestEvaluateDecision_BlockMimeType(t *testing.T) {
	file := sqlc.File{
		Filename:  "evil.exe",
		MimeType:  "application/x-msdownload",
		SizeBytes: 123,
	}
	policies := []policy.Policy{
		{
			Name:  "block-exe",
			Rules: policy.Rules{BlockMimeTypes: []string{"application/x-msdownload"}},
		},
	}

	decision := evaluateDecision(&policy.Engine{}, file, policies)
	if decision.Action != "block" {
		t.Fatalf("expected block, got %s", decision.Action)
	}
}
