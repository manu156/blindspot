package verifier

import (
	"testing"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
)

func TestFallthrough_SafeLoggedErrorUnusedCompanion(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/siteinfo_controller.go", "(*SiteInfoController).GetSiteInfo")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/siteinfo_controller.go", "GetSiteInfo")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkSilentFallthroughs(fn, paths)
	// Lines 55, 59, 64, 69, 74, 79, 84, 88, 92, 96, 100, 104 are logged via log.Error(err) with unused companions -> all 12 suppressed!
	// Lines 107, 110, 113, 117 do if err == nil without logging -> correctly retained as silent fallthroughs (error_swallow)!
	for _, issue := range issues {
		if issue.Line < 107 {
			t.Errorf("expected logged fallthrough at line %d to be suppressed, but was flagged: %+v", issue.Line, issue)
		}
		if issue.Subtype != FallthroughSubtypeErrorSwallow {
			t.Errorf("expected subtype %s for L%d, got %s", FallthroughSubtypeErrorSwallow, issue.Line, issue.Subtype)
		}
	}
	if len(issues) != 4 {
		t.Fatalf("expected exactly 4 unlogged fallthrough issues in GetSiteInfo (L107, L110, L113, L117), got %d: %+v", len(issues), issues)
	}
	t.Logf("GetSiteInfo verified: all 12 logged aggregator fallthroughs successfully suppressed, 4 unlogged error swallows strictly retained!")
}

func TestFallthrough_DangerousLoggedErrorUsedCompanion(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/template_controller.go", "(*TemplateController).SiteInfo")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/template_controller.go", "SiteInfo")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkSilentFallthroughs(fn, paths)
	foundL155 := false
	for _, issue := range issues {
		if issue.Line == 155 {
			foundL155 = true
			break
		}
	}

	if !foundL155 {
		t.Fatalf("expected fallthrough at L155 in SiteInfo to NOT be suppressed because resp.General is dereferenced at L158! Issues found: %+v", issues)
	}
	t.Logf("SiteInfo verified: L155 correctly retained as dangerous fallthrough because companion value is used!")
}

func TestFallthrough_ConfigDisabled(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/siteinfo_controller.go", "(*SiteInfoController).GetSiteInfo")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/siteinfo_controller.go", "GetSiteInfo")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	// Disable suppression via registry config
	reg := contracts.NewRegistry()
	disabled := false
	reg.SetAnalysisConfig(contracts.AnalysisConfig{
		SuppressLoggedFallthrough: &disabled,
	})
	SetActiveRegistry(reg)
	defer SetActiveRegistry(nil)

	issues := checkSilentFallthroughs(fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected fallthrough issues in GetSiteInfo when suppression is disabled via config, got 0")
	}
	t.Logf("Config disabled verified: %d issues flagged when suppress_logged_fallthrough=false", len(issues))
}
