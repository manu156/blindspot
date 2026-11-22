package verifier

import (
	"fmt"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// checkUnsafeTypeAssertions detects direct interface type assertions that omit the comma-ok idiom.
func checkUnsafeTypeAssertions(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenLocations := make(map[string]bool)

	blockToPaths := make(map[int][]cfg.ExecutionPath)
	for _, p := range paths {
		for _, bID := range p.BlockIDs {
			blockToPaths[bID] = append(blockToPaths[bID], p)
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
			ta, ok := instr.(*ssa.TypeAssert)
			if !ok {
				continue
			}

			// Safe if developer used the comma-ok idiom: val, ok := x.(T)
			if ta.CommaOk {
				continue
			}

			pos := ta.Pos()
			if !pos.IsValid() {
				continue
			}
			line := fn.Prog.Fset.Position(pos).Line

			targetName := cfg.ResolveOperandName(ta.X)
			assertedTypeName := ta.AssertedType.String()
			locKey := fmt.Sprintf("%s:(%s):%d", targetName, assertedTypeName, line)
			if seenLocations[locKey] {
				continue
			}

			// Check if this type assertion is already guarded in a predecessor block
			if isTypeAssertGuarded(fn, block, ta) {
				continue
			}

			seenLocations[locKey] = true
			var pathIDs []string
			for _, p := range traversingPaths {
				pathIDs = append(pathIDs, p.ID)
			}

			exposure, exposureReason := ResolveIssueExposure(fn, ta.X, "unsafe_type_assertion")

			issues = append(issues, Issue{
				ID:             fmt.Sprintf("blindspot_typeassert_%d", line),
				Category:       CategoryCrash,
				Type:           "unsafe_type_assertion",
				Confidence:     ConfidenceProven,
				Severity:       SeverityHigh,
				Exposure:       exposure,
				ExposureReason: exposureReason,
				Title:          fmt.Sprintf("⚠️ Unsafe Type Assertion: %s.(%s)", targetName, assertedTypeName),
				Description:    fmt.Sprintf("Direct type assertion '%s.(%s)' at line %d does not use the comma-ok idiom ('val, ok := ...'). If '%s' dynamic interface type does not match %s at runtime, the program panics immediately with an interface conversion panic.", targetName, assertedTypeName, line, targetName, assertedTypeName),
				Line:           line,
				Target:         fmt.Sprintf("%s.(%s)", targetName, assertedTypeName),
				Remediation:    fmt.Sprintf("Use safe comma-ok assertion: if val, ok := %s.(%s); ok { ... } else { return ..., errors.New(\"invalid interface type\") }", targetName, assertedTypeName),
				PathIDs:        pathIDs,
			})
		}
	}

	return issues
}

func isTypeAssertGuarded(fn *ssa.Function, currBlock *ssa.BasicBlock, ta *ssa.TypeAssert) bool {
	// Look through predecessor blocks for a comma-ok assertion on ta.X with ta.AssertedType
	for _, pred := range currBlock.Preds {
		if pred == nil {
			continue
		}
		for _, instr := range pred.Instrs {
			if otherTa, ok := instr.(*ssa.TypeAssert); ok {
				if otherTa.CommaOk && otherTa.X == ta.X && otherTa.AssertedType == ta.AssertedType {
					return true
				}
			}
		}
	}
	return false
}
