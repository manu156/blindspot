package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
)

func TestBoundsChecker_SafeSliceAccess(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "SafeSliceAccess")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkBoundsOutOfRange(context.Background(), fn, paths)
	if len(issues) != 0 {
		t.Fatalf("expected 0 bounds issues for SafeSliceAccess, got %d: %+v", len(issues), issues)
	}
}

func TestBoundsChecker_BadSliceAccess(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadSliceAccess")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkBoundsOutOfRange(context.Background(), fn, paths)
	if len(issues) != 1 {
		t.Fatalf("expected 1 bounds issue for BadSliceAccess, got %d: %+v", len(issues), issues)
	}

	if issues[0].Type != "bounds_out_of_range" {
		t.Errorf("expected bounds_out_of_range, got %s", issues[0].Type)
	}
	t.Logf("Successfully flagged unguarded slice access: %s at L%d", issues[0].Title, issues[0].Line)
}

func TestBoundsChecker_AcceptLanguage(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/base/middleware/accept_language.go", "ExtractAndSetAcceptLanguage")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkBoundsOutOfRange(context.Background(), fn, paths)
	for _, issue := range issues {
		if issue.Line == 48 {
			t.Fatalf("regression: ExtractAndSetAcceptLanguage L48 tag[0] was falsely flagged: %+v", issue)
		}
	}
	t.Logf("ExtractAndSetAcceptLanguage L48 tag[0] verified safe by canonical value identity! (Total bounds issues: %d)", len(issues))
}

func TestBoundsChecker_SitemapPage(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/template_controller.go", "(*TemplateController).SitemapPage")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/template_controller.go", "SitemapPage")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkBoundsOutOfRange(context.Background(), fn, paths)
	for _, issue := range issues {
		if issue.Line == 693 {
			t.Fatalf("regression: SitemapPage L693 pageStr[1] was falsely flagged: %+v", issue)
		}
	}
	t.Logf("SitemapPage L693 pageStr[1] verified safe by canonical value identity! (Total bounds issues: %d)", len(issues))
}
