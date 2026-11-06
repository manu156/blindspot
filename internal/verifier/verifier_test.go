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

func TestVerifyDockerIPAMLeak(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/docker_ipam_leak.go", "CreateContainerEndpoint")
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

	if result.Proven != 1 {
		t.Fatalf("expected 1 proven rollback leak, got %d", result.Proven)
	}
	if result.Issues[0].Type != "rollback_leak" || result.Issues[0].Target != "allocateIP" {
		t.Fatalf("unexpected issue: %+v", result.Issues[0])
	}
}

func TestVerifyHelmUncheckedError(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/helm_validator_unchecked_err.go", "DeployChartRelease")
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

	hasUncheckedErr := false
	for _, issue := range result.Issues {
		if issue.Type == "unchecked_error" && issue.Target == "auditSecurityEvent" {
			hasUncheckedErr = true
			break
		}
	}
	if !hasUncheckedErr {
		t.Fatalf("expected unchecked_error issue for auditSecurityEvent")
	}
}

func TestVerifyMinIOFallthrough(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/minio_cve_fallthrough.go", "ValidateUploadRequest")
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

	if result.Potential != 1 {
		t.Fatalf("expected 1 potential fallthrough issue, got %d", result.Potential)
	}
	if result.Issues[0].Type != "silent_fallthrough" {
		t.Fatalf("unexpected issue type: %s", result.Issues[0].Type)
	}
}
