package verifier

import (
	"fmt"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// checkContextLeaks detects context creation (context.WithCancel/Timeout/Deadline) where cancel() is not deferred.
func checkContextLeaks(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenLocations := make(map[string]bool)

	blockToPaths := make(map[int][]cfg.ExecutionPath)
	for _, p := range paths {
		for _, bID := range p.BlockIDs {
			blockToPaths[bID] = append(blockToPaths[bID], p)
		}
	}

	// Collect all deferred values in the function
	deferredValues := make(map[ssa.Value]bool)
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			if def, ok := instr.(*ssa.Defer); ok {
				deferredValues[def.Call.Value] = true
			}
		}
	}

	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		traversingPaths := blockToPaths[block.Index]
		if len(traversingPaths) == 0 {
			continue
		}

		for _, instr := range block.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}

			callee := call.Common().StaticCallee()
			if callee == nil {
				continue
			}

			name := callee.Name()
			isContextConstructor := (name == "WithCancel" || name == "WithTimeout" || name == "WithDeadline") &&
				callee.Pkg != nil && callee.Pkg.Pkg.Path() == "context"

			if !isContextConstructor {
				continue
			}

			pos := call.Pos()
			if !pos.IsValid() {
				continue
			}
			line := fn.Prog.Fset.Position(pos).Line
			locKey := fmt.Sprintf("%s:%d", name, line)
			if seenLocations[locKey] {
				continue
			}

			// Find the cancel function return value (index 1 of tuple)
			var cancelVal ssa.Value
			if call.Referrers() != nil {
				for _, ref := range *call.Referrers() {
					if extract, ok := ref.(*ssa.Extract); ok && extract.Index == 1 {
						cancelVal = extract
						break
					}
				}
			}

			// If cancelVal is in a defer statement, it's safe across all exits
			if cancelVal != nil && deferredValues[cancelVal] {
				continue
			}

			// If no defer cancel(), find error or early return paths that exit without calling cancel()
			var vulnerablePaths []string
			for _, p := range traversingPaths {
				if !pathInvokesCancel(fn, p, cancelVal) {
					vulnerablePaths = append(vulnerablePaths, p.ID)
				}
			}

			if len(vulnerablePaths) > 0 {
				seenLocations[locKey] = true
				exposure, exposureReason := ResolveIssueExposure(fn, cancelVal, "context_leak")

				issues = append(issues, Issue{
					ID:             fmt.Sprintf("blindspot_context_leak_%d", line),
					Category:       CategoryResourceLeak,
					Type:           "context_leak",
					Confidence:     ConfidenceProven,
					Severity:       SeverityHigh,
					Exposure:       exposure,
					ExposureReason: exposureReason,
					Title:          fmt.Sprintf("⚠️ Context Cancel Leak: context.%s()", name),
					Description:    fmt.Sprintf("Context created with 'context.%s()' at line %d, but cancel() is not deferred ('defer cancel()'). Early return or error paths exit without invoking cancel(), leaking background timers and goroutines.", name, line),
					Line:           line,
					Target:         fmt.Sprintf("context.%s", name),
					Remediation:    "Add immediately after context creation: defer cancel()",
					PathIDs:        vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func pathInvokesCancel(fn *ssa.Function, path cfg.ExecutionPath, cancelVal ssa.Value) bool {
	if cancelVal == nil {
		return false
	}
	blockSet := make(map[int]bool)
	for _, bID := range path.BlockIDs {
		blockSet[bID] = true
	}

	if cancelVal.Referrers() != nil {
		for _, ref := range *cancelVal.Referrers() {
			if call, ok := ref.(*ssa.Call); ok && call.Block() != nil {
				if blockSet[call.Block().Index] {
					return true
				}
			}
		}
	}
	return false
}
