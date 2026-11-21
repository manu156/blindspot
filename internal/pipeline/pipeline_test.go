package pipeline

import (
	"context"
	"path/filepath"
	"testing"
)

func TestPipelinePhase1And2(t *testing.T) {
	testFile, err := filepath.Abs("../../testdata/fixtures/order_handler.go")
	if err != nil {
		t.Fatalf("failed to resolve path: %v", err)
	}

	opts := Options{
		FilePath:    testFile,
		FuncName:    "ProcessOrder",
		SkipLLM:     true,
		SkipSMT:     false,
		ProjectRoot: "../..",
	}

	result, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pipeline run failed: %v", err)
	}

	if result.Analysis == nil {
		t.Fatal("expected non-nil AnalysisResult")
	}
	if result.Analysis.TotalPaths != 17 {
		t.Errorf("expected 17 total paths, got %d", result.Analysis.TotalPaths)
	}

	if result.PruneStats == nil {
		t.Fatal("expected non-nil PruneStats")
	}
	if result.PruneStats.Errors != 0 {
		t.Errorf("expected 0 Z3 errors, got %d", result.PruneStats.Errors)
	}
	if result.PruneStats.Feasible != 17 {
		t.Errorf("expected 17 feasible paths, got %d", result.PruneStats.Feasible)
	}
}
