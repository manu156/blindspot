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

	// 1. Formally Proven Nil Dereference Checker (SMT Ground Truth)
	result.Issues = append(result.Issues, checkNilDereferences(ctx, fn, paths)...)

	// 2. Formally Proven Slice / Array Bounds Out of Range Checker (SMT Ground Truth)
	result.Issues = append(result.Issues, checkBoundsOutOfRange(ctx, fn, paths)...)

	// 3. Formally Proven Unsafe Type Assertion Checker
	result.Issues = append(result.Issues, checkUnsafeTypeAssertions(fn, paths)...)

	// 4. Formally Proven Nil Map Assignment Checker (SMT Ground Truth)
	result.Issues = append(result.Issues, checkNilMapUpdates(ctx, fn, paths)...)

	// 5. Formally Proven Context & Timer Cancel Leak Checker
	result.Issues = append(result.Issues, checkContextLeaks(fn, paths)...)

	// 6. Formally Proven Unchecked Error Return Checker
	result.Issues = append(result.Issues, checkUncheckedErrors(fn, paths)...)

	// 7. Formally Proven Discarded Error Return Checker
	result.Issues = append(result.Issues, checkDiscardedReturnErrors(fn, paths)...)

	// 8. Formally Proven Rollback & State Compensation Leak Checker
	result.Issues = append(result.Issues, checkRollbackLeaks(fn, paths)...)

	// 9. Potential / Unsure Silent Fallthrough Checker (Tier 2: Collapsed by Default)
	result.Issues = append(result.Issues, checkSilentFallthroughs(fn, paths)...)

	// Count proven vs potential and exposure stats
	for _, issue := range result.Issues {
		if issue.Confidence == ConfidenceProven {
			result.Proven++
		} else {
			result.Potential++
		}
		if issue.Exposure == ExposureReachable {
			result.Reachable++
		} else if issue.Exposure == ExposureUnshieldedAPI {
			result.UnshieldedAPI++
		}
	}
	result.Total = len(result.Issues)

	return result
}
