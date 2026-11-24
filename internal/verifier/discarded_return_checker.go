package verifier

import (
	"fmt"
	"go/constant"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
	"golang.org/x/tools/go/ssa"
)

// checkDiscardedReturnErrors detects branches where an error condition (err != nil) is checked,
// but the branch explicitly returns a nil error without logging or returning fallback values.
func checkDiscardedReturnErrors(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	if fn == nil || fn.Signature == nil || fn.Signature.Results() == nil {
		return nil
	}

	results := fn.Signature.Results()
	var errIndices []int
	for i := 0; i < results.Len(); i++ {
		if isErrorType(results.At(i).Type()) {
			errIndices = append(errIndices, i)
		}
	}
	if len(errIndices) == 0 {
		return nil // Function does not return an error
	}

	var issues []Issue
	seenLocations := make(map[string]bool)
	reg := contracts.GetActiveRegistry()

	for _, block := range fn.Blocks {
		if block == nil || len(block.Succs) != 2 || len(block.Instrs) == 0 {
			continue
		}

		lastInstr := block.Instrs[len(block.Instrs)-1]
		ifInstr, ok := lastInstr.(*ssa.If)
		if !ok {
			continue
		}

		errVal, isErrCheck, isNegated := extractErrorCondition(ifInstr.Cond)
		if !isErrCheck || errVal == nil {
			continue
		}

		var errorBranch *ssa.BasicBlock
		var normalBranch *ssa.BasicBlock
		if isNegated {
			// err == nil -> trueBlock is normal, falseBlock is error
			errorBranch = block.Succs[1]
			normalBranch = block.Succs[0]
		} else {
			// err != nil -> trueBlock is error, falseBlock is normal
			errorBranch = block.Succs[0]
			normalBranch = block.Succs[1]
		}

		// Find all returns strictly within errorBranch
		returns := findReturnsInBranch(errorBranch, normalBranch)
		for _, ret := range returns {
			// Check if any error return slot is explicitly nil
			isDiscarded := false
			for _, errIdx := range errIndices {
				if errIdx < len(ret.Results) && isConstNil(ret.Results[errIdx]) {
					isDiscarded = true
					break
				}
			}
			if !isDiscarded {
				continue
			}

			// Check if error was acknowledged in the error branch
			if isErrorAcknowledgedInBranch(errorBranch, normalBranch, errVal, reg) {
				continue
			}

			// Check if a valid non-zero fallback was returned among companion values
			hasValidFallback := false
			for i, res := range ret.Results {
				if containsInt(errIndices, i) {
					continue
				}
				if !isZeroValue(res) {
					hasValidFallback = true
					break
				}
			}
			if hasValidFallback {
				continue
			}

			line := 0
			if ret.Pos().IsValid() && fn.Prog != nil && fn.Prog.Fset != nil {
				line = fn.Prog.Fset.Position(ret.Pos()).Line
			}
			if line == 0 {
				line = getBlockLine(fn, errorBranch)
			}
			if line == 0 {
				line = getBlockLine(fn, block)
			}
			locKey := fmt.Sprintf("discarded_err_%d", line)
			if seenLocations[locKey] {
				continue
			}
			seenLocations[locKey] = true

			condName := resolveConditionName(ifInstr.Cond)
			exposure, exposureReason := ResolveIssueExposure(fn, nil, "discarded_return_error")

			issues = append(issues, Issue{
				ID:             fmt.Sprintf("blindspot_discarded_err_%d", line),
				Category:       CategoryCorrectness,
				Type:           "discarded_return_error",
				Confidence:     ConfidenceProven,
				Severity:       SeverityWarning,
				Exposure:       exposure,
				ExposureReason: exposureReason,
				Title:          fmt.Sprintf("⚠️ Discarded Error Return at L%d", line),
				Description:    fmt.Sprintf("Branch executes under error condition '%s', but returns nil error without logging or fallback values, silently dropping the failure.", condName),
				Line:           line,
				Target:         condName,
				Remediation:    "Explicitly return the error ('return err' or 'return nil, err') or log it if the failure is intended to be swallowed.",
			})
		}
	}

	return issues
}

func findReturnsInBranch(start, stop *ssa.BasicBlock) []*ssa.Return {
	var returns []*ssa.Return
	visited := make(map[*ssa.BasicBlock]bool)
	queue := []*ssa.BasicBlock{start}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if curr == nil || curr == stop || visited[curr] {
			continue
		}
		visited[curr] = true

		for _, instr := range curr.Instrs {
			if ret, ok := instr.(*ssa.Return); ok {
				returns = append(returns, ret)
			}
		}

		for _, succ := range curr.Succs {
			if succ != stop && !visited[succ] {
				queue = append(queue, succ)
			}
		}
	}

	return returns
}

func isErrorAcknowledgedInBranch(start, stop *ssa.BasicBlock, errVal ssa.Value, reg *contracts.Registry) bool {
	visited := make(map[*ssa.BasicBlock]bool)
	queue := []*ssa.BasicBlock{start}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if curr == nil || curr == stop || visited[curr] {
			continue
		}
		visited[curr] = true

		if isErrorAcknowledgedInBlock(curr, errVal, reg) {
			return true
		}

		for _, succ := range curr.Succs {
			if succ != stop && !visited[succ] {
				queue = append(queue, succ)
			}
		}
	}

	return false
}

func isZeroValue(v ssa.Value) bool {
	if v == nil {
		return true
	}
	if isConstNil(v) {
		return true
	}
	if c, ok := v.(*ssa.Const); ok {
		if c.Value != nil {
			switch c.Value.Kind() {
			case constant.String:
				return constant.StringVal(c.Value) == ""
			case constant.Int:
				i, _ := constant.Int64Val(c.Value)
				return i == 0
			case constant.Bool:
				return !constant.BoolVal(c.Value)
			}
		}
		if c.String() == `""` || c.String() == "0" || c.String() == "false" || c.String() == "nil" {
			return true
		}
	}
	return false
}

func containsInt(slice []int, val int) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}
