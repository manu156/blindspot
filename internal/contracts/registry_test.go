package contracts

import (
	"path/filepath"
	"testing"
)

func TestBuiltinFrameworkLoading(t *testing.T) {
	frameworks, err := loadBuiltinFrameworks()
	if err != nil {
		t.Fatalf("loadBuiltinFrameworks failed: %v", err)
	}

	for _, expected := range []string{"gin", "net_http", "cobra"} {
		if fw, ok := frameworks[expected]; !ok || fw == nil {
			t.Errorf("expected embedded framework %q not found", expected)
		} else {
			if fw.Package == "" {
				t.Errorf("framework %q missing package field", expected)
			}
		}
	}
}

func TestRegistryTypeMatching(t *testing.T) {
	reg := NewRegistry()
	fw := &FrameworkConfig{
		Name:    "gin",
		Package: "github.com/gin-gonic/gin",
		InjectedParameters: []InjectedParameter{
			{Type: "*github.com/gin-gonic/gin.Context"},
		},
	}
	reg.RegisterFramework(fw)

	// Direct check
	if !reg.nonNilTypes["*github.com/gin-gonic/gin.Context"] {
		t.Errorf("expected *github.com/gin-gonic/gin.Context to be registered")
	}

	// Negative test: Custom fake type must NOT match
	if reg.nonNilTypes["*mycustom/fakegin.Context"] {
		t.Errorf("false positive: *mycustom/fakegin.Context should not match")
	}
}

func TestProjectConfigLoading(t *testing.T) {
	answerDir := filepath.Join("..", "..", "testdata", "repos", "answer")
	reg, err := LoadProjectContracts(answerDir)
	if err != nil {
		t.Fatalf("LoadProjectContracts failed: %v", err)
	}

	if _, ok := reg.frameworks["gin"]; !ok {
		t.Errorf("expected gin framework to be active in answer project")
	}

	if !reg.nonNilTypes["context.Context"] {
		t.Errorf("expected context.Context to be registered non-nil in answer project")
	}

	// Test package wildcard matching
	matchingPkg := "github.com/apache/answer/internal/service/badge"
	nonMatchingPkg := "github.com/apache/answer/pkg/uid"

	matched := false
	for _, p := range reg.injectedReceivers.Packages {
		if matchPackagePattern(matchingPkg, p) {
			matched = true
			break
		}
	}
	if !matched {
		t.Errorf("expected package %q to match injected receivers pattern", matchingPkg)
	}

	matchedNon := false
	for _, p := range reg.injectedReceivers.Packages {
		if matchPackagePattern(nonMatchingPkg, p) {
			matchedNon = true
			break
		}
	}
	if matchedNon {
		t.Errorf("package %q should NOT match injected receivers pattern", nonMatchingPkg)
	}
}
