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

func TestVerifyK8sCVE(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/k8s_cve_2024_0793.go", "ComputeStabilizationWindow")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Proven != 2 {
		t.Fatalf("expected 2 proven blindspots (CVE-2024-0793), got %d", result.Proven)
	}
	if result.Issues[0].Target != "spec.Behavior.ScaleUp" || result.Issues[1].Target != "spec.Behavior.ScaleDown" {
		t.Fatalf("unexpected blindspot targets: %+v, %+v", result.Issues[0].Target, result.Issues[1].Target)
	}
}
