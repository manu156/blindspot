package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
)

func TestDiscardedReturnErrors_RealApacheAnswerBugs(t *testing.T) {
	// Bug 11 (PR #1647): CaptchaRepo.SetActionType
	fnCaptcha, err := cfg.LoadFunction("../../testdata/repos/answer/internal/repo/captcha/captcha.go", "SetActionType")
	if err != nil {
		t.Fatalf("failed to load SetActionType: %v", err)
	}
	resCaptcha := VerifyFunction(context.Background(), fnCaptcha, cfg.HarvestPaths(fnCaptcha))
	foundCaptcha := false
	for _, issue := range resCaptcha.Issues {
		if issue.Type == "discarded_return_error" && issue.Line == 56 {
			foundCaptcha = true
			if issue.Confidence != ConfidenceProven {
				t.Errorf("expected ConfidenceProven, got %s", issue.Confidence)
			}
			if issue.Severity != SeverityWarning {
				t.Errorf("expected SeverityWarning, got %s", issue.Severity)
			}
		}
	}
	if !foundCaptcha {
		t.Fatalf("expected discarded_return_error on SetActionType at L56, issues found: %+v", resCaptcha.Issues)
	}

	// Bug 13 (PR #1647): RevisionService.CheckCanUpdateRevision
	fnRev, err := cfg.LoadFunction("../../testdata/repos/answer/internal/service/content/revision_service.go", "CheckCanUpdateRevision")
	if err != nil {
		t.Fatalf("failed to load CheckCanUpdateRevision: %v", err)
	}
	resRev := VerifyFunction(context.Background(), fnRev, cfg.HarvestPaths(fnRev))
	foundRev := false
	for _, issue := range resRev.Issues {
		if issue.Type == "discarded_return_error" && issue.Line == 511 {
			foundRev = true
			if issue.Confidence != ConfidenceProven {
				t.Errorf("expected ConfidenceProven, got %s", issue.Confidence)
			}
			if issue.Severity != SeverityWarning {
				t.Errorf("expected SeverityWarning, got %s", issue.Severity)
			}
		}
	}
	if !foundRev {
		t.Fatalf("expected discarded_return_error on CheckCanUpdateRevision at L511, issues found: %+v", resRev.Issues)
	}
}

func TestDiscardedReturnErrors_Fixtures(t *testing.T) {
	// Case 1: Defective function returning nil error
	fnBad, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateDiscardedReturnError")
	if err != nil {
		t.Fatalf("failed to load DemonstrateDiscardedReturnError: %v", err)
	}
	resBad := VerifyFunction(context.Background(), fnBad, cfg.HarvestPaths(fnBad))
	foundBad := false
	for _, issue := range resBad.Issues {
		if issue.Type == "discarded_return_error" {
			foundBad = true
		}
	}
	if !foundBad {
		t.Fatalf("expected DemonstrateDiscardedReturnError to be flagged, got %+v", resBad.Issues)
	}

	// Case 2: Safe fallback return (returns valid non-nil object)
	fnSafe, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateSafeFallbackReturn")
	if err != nil {
		t.Fatalf("failed to load DemonstrateSafeFallbackReturn: %v", err)
	}
	resSafe := VerifyFunction(context.Background(), fnSafe, cfg.HarvestPaths(fnSafe))
	for _, issue := range resSafe.Issues {
		if issue.Type == "discarded_return_error" {
			t.Fatalf("unexpected discarded_return_error on safe fallback return: %+v", issue)
		}
	}
}
