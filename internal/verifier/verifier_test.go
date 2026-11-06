package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
)

func TestVerifyAccountCheckout(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/blindspot_cases.go", "ProcessAccountCheckout")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Proven == 0 {
		t.Errorf("expected proven blindspots, got 0")
	}
}
