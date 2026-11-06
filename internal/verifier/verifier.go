package verifier

import (
	"context"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// VerifyFunction runs all formal SMT and static blindspot checks on a function.
func VerifyFunction(ctx context.Context, fn *ssa.Function, paths []cfg.ExecutionPath) *VerificationResult {
	result := &VerificationResult{
		Function: fn.Name(),
	}

	// 1. Formally Proven Nil Dereference & Panic Checker (SMT Ground Truth)
	nilIssues := checkNilDereferences(ctx, fn, paths)
	result.Issues = append(result.Issues, nilIssues...)

	// 2. Formally Proven Unchecked Error Return Checker
	errIssues := checkUncheckedErrors(fn, paths)
	result.Issues = append(result.Issues, errIssues...)

	// 3. Formally Proven Rollback & Cleanup Leak Checker
	rollbackIssues := checkRollbackLeaks(fn, paths)
	result.Issues = append(result.Issues, rollbackIssues...)

	// 4. Potential / Unsure Silent Fallthrough Checker (Tier 2: Collapsed by Default)
	fallthroughIssues := checkSilentFallthroughs(fn, paths)
	result.Issues = append(result.Issues, fallthroughIssues...)

	// Count proven vs potential
	for _, issue := range result.Issues {
		if issue.Confidence == ConfidenceProven {
			result.Proven++
		} else {
			result.Potential++
		}
	}
	result.Total = len(result.Issues)

	return result
}
