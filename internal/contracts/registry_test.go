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

func TestBuiltinStdlibLoading(t *testing.T) {
	libs, err := loadBuiltinLibraries()
	if err != nil {
		t.Fatalf("loadBuiltinLibraries failed: %v", err)
	}

	for _, expectedPkg := range []string{"os/exec", "fmt", "strings", "bytes", "errors"} {
		if lib, ok := libs[expectedPkg]; !ok || lib == nil {
			t.Errorf("expected embedded stdlib package %q not found", expectedPkg)
		} else {
			if len(lib.Functions) == 0 {
				t.Errorf("expected stdlib package %q to declare functions", expectedPkg)
			}
		}
	}
}

func TestLibraryContractRegistration(t *testing.T) {
	reg, err := LoadProjectContracts("")
	if err != nil {
		t.Fatalf("LoadProjectContracts failed: %v", err)
	}

	// 1. Verify os/exec.Command return contract
	if !reg.IsGuaranteedNonNilReturn("os/exec", "Command", 0) {
		t.Errorf("expected os/exec.Command return 0 to be guaranteed non-nil")
	}
	if !reg.IsGuaranteedNonNilReturn("os/exec", "CommandContext", 0) {
		t.Errorf("expected os/exec.CommandContext return 0 to be guaranteed non-nil")
	}
	if reg.IsGuaranteedNonNilReturn("os/exec", "Command", 1) {
		t.Errorf("unexpected non-nil return for index 1 on os/exec.Command")
	}

	// 2. Verify fmt.Println ignored error contract
	if !reg.IsIgnoredErrorCall("fmt", "Println") {
		t.Errorf("expected fmt.Println to be marked as ignored error call")
	}
	if !reg.IsIgnoredErrorCall("fmt", "Printf") {
		t.Errorf("expected fmt.Printf to be marked as ignored error call")
	}
	if reg.IsIgnoredErrorCall("os", "Open") {
		t.Errorf("os.Open should NOT be an ignored error call")
	}

	// 3. Custom library registration
	customLib := &LibraryContract{
		Package: "my/custom/pkg",
		Functions: []LibraryFunctionContract{
			{
				Name:        "MustAlloc",
				Returns:     map[int]string{0: "non_nil"},
				IgnoreError: false,
			},
			{
				Name:        "SafeLog",
				IgnoreError: true,
			},
		},
	}
	reg.RegisterLibrary(customLib)

	if !reg.IsGuaranteedNonNilReturn("my/custom/pkg", "MustAlloc", 0) {
		t.Errorf("expected my/custom/pkg.MustAlloc to be guaranteed non-nil")
	}
	if !reg.IsIgnoredErrorCall("my/custom/pkg", "SafeLog") {
		t.Errorf("expected my/custom/pkg.SafeLog to be ignored error call")
	}
}

func TestRegistryLogicGapsConfig(t *testing.T) {
	reg := NewRegistry()

	// Default: should report domain flow splits (zero false negatives)
	if !reg.ShouldReportDomainFlowSplits() {
		t.Errorf("expected ShouldReportDomainFlowSplits to default to true")
	}

	// Suppression check: empty config should not suppress
	suppressed, _ := reg.IsLogicGapSuppressed("myFunc", 100)
	if suppressed {
		t.Errorf("expected no suppression on empty config")
	}

	// Disable domain flow splits
	reportFlow := false
	reg.SetAnalysisConfig(AnalysisConfig{
		LogicGaps: LogicGapsConfig{
			ReportDomainFlowSplits: &reportFlow,
			Suppress: []SuppressionRule{
				{
					EntryPoint: "QuestionList",
					Line:       247,
					Reason:     "Pagination URL formatting",
				},
				{
					EntryPoint: "Search",
					Line:       0, // all lines
					Reason:     "Unauthenticated fallback",
				},
			},
		},
	})

	if reg.ShouldReportDomainFlowSplits() {
		t.Errorf("expected ShouldReportDomainFlowSplits to be false")
	}

	// Test suppression rule 1 (specific line)
	sup1, reason1 := reg.IsLogicGapSuppressed("controller.(*QuestionController).QuestionList", 247)
	if !sup1 || reason1 != "Pagination URL formatting" {
		t.Errorf("expected suppression of QuestionList:247 with reason, got %v (%s)", sup1, reason1)
	}
	sup1OtherLine, _ := reg.IsLogicGapSuppressed("controller.(*QuestionController).QuestionList", 248)
	if sup1OtherLine {
		t.Errorf("unexpected suppression of QuestionList on different line 248")
	}

	// Test suppression rule 2 (all lines in Search)
	sup2, reason2 := reg.IsLogicGapSuppressed("controller.Search", 72)
	if !sup2 || reason2 != "Unauthenticated fallback" {
		t.Errorf("expected suppression of Search:72, got %v (%s)", sup2, reason2)
	}
}
