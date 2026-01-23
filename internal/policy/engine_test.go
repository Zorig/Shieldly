package policy

import "testing"

func TestEngineEvaluate_BlockMimeType(t *testing.T) {
	engine := &Engine{}
	policies := []Policy{
		{
			Name:  "block-exe",
			Rules: Rules{BlockMimeTypes: []string{"application/x-msdownload"}},
		},
	}

	decision := engine.Evaluate(File{MimeType: "application/x-msdownload"}, policies)
	if decision.Action != "block" {
		t.Fatalf("expected block, got %s", decision.Action)
	}
	if decision.Reason == "" {
		t.Fatalf("expected reason to be set")
	}
}

func TestEngineEvaluate_BlockMaxSize(t *testing.T) {
	engine := &Engine{}
	max := int64(100)
	policies := []Policy{
		{
			Name:  "max-size",
			Rules: Rules{MaxSizeBytes: &max},
		},
	}

	decision := engine.Evaluate(File{SizeBytes: 101}, policies)
	if decision.Action != "block" {
		t.Fatalf("expected block, got %s", decision.Action)
	}
}

func TestEngineEvaluate_Allow(t *testing.T) {
	engine := &Engine{}
	policies := []Policy{
		{
			Name:  "max-size",
			Rules: Rules{MaxSizeBytes: ptrInt64(500)},
		},
	}

	decision := engine.Evaluate(File{MimeType: "application/pdf", SizeBytes: 100}, policies)
	if decision.Action != "allow" {
		t.Fatalf("expected allow, got %s", decision.Action)
	}
}

func ptrInt64(value int64) *int64 {
	return &value
}
