package cfg

import (
	"testing"
)

func TestLoadProject(t *testing.T) {
	manifest, _, fnMap, err := LoadProject("../../testdata/fixtures")
	if err != nil {
		t.Fatalf("failed to load project: %v", err)
	}

	t.Logf("Project %q has %d entry points:", manifest.Name, len(manifest.EntryPoints))
	for _, ep := range manifest.EntryPoints {
		t.Logf("  [%s] %s (%s:%d)", ep.Category, ep.Name, ep.File, ep.Line)
	}

	if len(manifest.EntryPoints) == 0 {
		t.Fatal("expected entry points, got 0")
	}

	if len(fnMap) == 0 {
		t.Fatal("expected functions in fnMap")
	}

	// Verify categories are found
	categoriesFound := make(map[EntryPointCategory]bool)
	for _, ep := range manifest.EntryPoints {
		categoriesFound[ep.Category] = true
	}
	if !categoriesFound[CategoryRoute] {
		t.Error("expected at least one CategoryRoute")
	}
	if !categoriesFound[CategoryCLI] {
		t.Error("expected at least one CategoryCLI")
	}
	if !categoriesFound[CategoryWorker] {
		t.Error("expected at least one CategoryWorker")
	}
	if !categoriesFound[CategoryPublicAPI] {
		t.Error("expected at least one CategoryPublicAPI")
	}

	// Verify known exported functions are present
	expected := []string{
		"ProcessAccountCheckout",
		"ComputeStabilizationWindow",
		"CreateContainerEndpoint",
		"DeployChartRelease",
		"ValidateUploadRequest",
		"ProcessOrder",
	}

	for _, exp := range expected {
		found := false
		for _, ep := range manifest.EntryPoints {
			if ep.Name == exp {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected entry point %q not found", exp)
		}
	}
}
