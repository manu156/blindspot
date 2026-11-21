package cfg

import (
	"path/filepath"
	"testing"
)

func TestLoadAndHarvestPaths(t *testing.T) {
	testFile, err := filepath.Abs("../../testdata/fixtures/order_handler.go")
	if err != nil {
		t.Fatalf("failed to resolve path: %v", err)
	}

	fn, err := LoadFunction(testFile, "ProcessOrder")
	if err != nil {
		t.Fatalf("LoadFunction failed: %v", err)
	}
	if fn == nil {
		t.Fatal("expected non-nil function")
	}

	paths := HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected at least 1 path, got 0")
	}

	// Verify path structure
	foundValidationGuard := false
	for _, p := range paths {
		if len(p.Conditions) > 0 {
			firstCond := p.Conditions[0]
			if firstCond.LHS == "req.UserID" {
				foundValidationGuard = true
				if firstCond.SourceLine == 0 {
					t.Errorf("expected non-zero source line for req.UserID condition, got %d", firstCond.SourceLine)
				}
			}
		}
	}

	if !foundValidationGuard {
		t.Error("expected to find req.UserID guard condition among extracted paths")
	}
}

func TestInventoryLoopBounding(t *testing.T) {
	testFile, err := filepath.Abs("../../testdata/fixtures/inventory_checker.go")
	if err != nil {
		t.Fatalf("failed to resolve path: %v", err)
	}

	fn, err := LoadFunction(testFile, "AllocateInventory")
	if err != nil {
		t.Fatalf("LoadFunction failed: %v", err)
	}

	// Should terminate without infinite loop (k=1 bounding)
	paths := HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths from AllocateInventory, got 0")
	}
}
