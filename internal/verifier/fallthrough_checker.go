package verifier

import (
	"fmt"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// checkSilentFallthroughs detects unhandled branch splits where one branch mutates or validates,
// while the other falls through into normal execution without setting or checking values.
// These are marked as ConfidencePotential and collapsed by default in the visualizer.
func checkSilentFallthroughs(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenLocations := make(map[string]bool)

	for _, block := range fn.Blocks {
		if block == nil || len(block.Succs) != 2 {
			continue
		}

		if len(block.Instrs) == 0 {
			continue
		}

		lastInstr := block.Instrs[len(block.Instrs)-1]
		ifInstr, ok := lastInstr.(*ssa.If)
		if !ok {
			continue
		}

		line := getBlockLine(fn, block)
		if line == 0 {
			continue
		}

		trueBlock := block.Succs[0]
		falseBlock := block.Succs[1]

		// If either successor is a direct terminal (return), this is a guard or exit, not a fallthrough
		if blockHasReturn(trueBlock) || blockHasReturn(falseBlock) {
			continue
		}

		// Detect if this if-statement has a direct fallthrough into the continuation block
		isFallthrough := false
		if len(trueBlock.Succs) == 1 && trueBlock.Succs[0] == falseBlock {
			isFallthrough = true
		} else if len(falseBlock.Succs) == 1 && falseBlock.Succs[0] == trueBlock {
			isFallthrough = true
		} else if len(trueBlock.Succs) == 1 && len(falseBlock.Succs) == 1 && trueBlock.Succs[0] == falseBlock.Succs[0] {
			isFallthrough = true
		}

		if isFallthrough {
			locKey := fmt.Sprintf("fallthrough_%d", line)
			if seenLocations[locKey] {
				continue
			}
			seenLocations[locKey] = true

			condName := resolveConditionName(ifInstr.Cond)
			exposure, exposureReason := ResolveIssueExposure(fn, nil, "silent_fallthrough")

			issues = append(issues, Issue{
				ID:             fmt.Sprintf("blindspot_fallthrough_%d", line),
				Category:       CategoryLogicGap,
				Type:           "silent_fallthrough",
				Confidence:     ConfidencePotential, // Tier 2: Collapsed by default
				Severity:       SeverityWarning,
				Exposure:       exposure,
				ExposureReason: exposureReason,
				Title:          fmt.Sprintf("Potential Silent Fallthrough at L%d", line),
				Description:    fmt.Sprintf("Decision on '%s' at line %d handles one branch with computations, but the alternate branch falls through silently to normal execution without explicit assignments or verification.", condName, line),
				Line:           line,
				Target:         condName,
				Remediation:    "Verify whether the fallthrough branch is intentional (default behavior) or represents an unhandled domain case.",
			})
		}
	}

	return issues
}

func getBlockLine(fn *ssa.Function, block *ssa.BasicBlock) int {
	if block == nil {
		return 0
	}
	for i := len(block.Instrs) - 1; i >= 0; i-- {
		pos := block.Instrs[i].Pos()
		if pos.IsValid() {
			return fn.Prog.Fset.Position(pos).Line
		}
	}
	return 0
}

func blockHasReturn(b *ssa.BasicBlock) bool {
	if b == nil {
		return false
	}
	for _, instr := range b.Instrs {
		if _, ok := instr.(*ssa.Return); ok {
			return true
		}
	}
	return false
}

func countNonJumpInstrs(b *ssa.BasicBlock) int {
	count := 0
	for _, instr := range b.Instrs {
		switch instr.(type) {
		case *ssa.Jump, *ssa.If, *ssa.Return:
			// Control flow jumps don't count as domain computations
		default:
			count++
		}
	}
	return count
}

func resolveConditionName(v ssa.Value) string {
	if v == nil {
		return "condition"
	}
	if binop, ok := v.(*ssa.BinOp); ok {
		x := cfg.ResolveOperandName(binop.X)
		y := cfg.ResolveOperandName(binop.Y)
		return fmt.Sprintf("%s %s %s", x, binop.Op.String(), y)
	}
	return cfg.ResolveOperandName(v)
}
