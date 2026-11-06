package verifier

import (
	"fmt"
	"go/types"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// checkUncheckedErrors finds external calls returning errors that are not checked before a success return.
func checkUncheckedErrors(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenCalls := make(map[string]bool)

	// Map block IDs to paths traversing them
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
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}

			errValue, callName := extractReturnedError(call)
			if errValue == nil || callName == "" {
				continue
			}

			pos := call.Pos()
			line := fn.Prog.Fset.Position(pos).Line
			callKey := fmt.Sprintf("%s:%d", callName, line)
			if seenCalls[callKey] {
				continue
			}

			// Check if errValue is ever tested in an If instruction in the function
			if isErrorChecked(errValue) {
				continue
			}

			// Find paths that execute this call and reach a successful return (nil error)
			var vulnerablePaths []string
			for _, p := range traversingPaths {
				if isSuccessTerminal(p) {
					vulnerablePaths = append(vulnerablePaths, p.ID)
				}
			}

			if len(vulnerablePaths) > 0 {
				seenCalls[callKey] = true
				issues = append(issues, Issue{
					ID:          fmt.Sprintf("blindspot_err_%d", line),
					Type:        "unchecked_error",
					Confidence:  ConfidenceProven,
					Severity:    "high",
					Title:       fmt.Sprintf("⚠️ Unchecked Error: %s()", callName),
					Description: fmt.Sprintf("Call to %s() at line %d returns an error, but the returned error is never checked before reaching a successful return.", callName, line),
					Line:        line,
					Target:      callName,
					Remediation: fmt.Sprintf("Add check: if err != nil { return nil, fmt.Errorf(\"%s failed: %%w\", err) }", callName),
					PathIDs:     vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func extractReturnedError(call *ssa.Call) (ssa.Value, string) {
	callCommon := call.Common()
	if callCommon == nil {
		return nil, ""
	}

	callName := ""
	if callCommon.StaticCallee() != nil {
		callName = callCommon.StaticCallee().Name()
	} else if callCommon.Method != nil {
		callName = callCommon.Method.Name()
	} else {
		callName = callCommon.Value.Name()
	}

	// Ignore standard library error constructors (e.g. errors.New, fmt.Errorf)
	if callName == "New" || callName == "Errorf" || strings.HasPrefix(callName, "Sprint") {
		return nil, ""
	}

	// Case 1: Call returns error directly
	if isErrorType(call.Type()) {
		return call, callName
	}

	// Case 2: Call returns tuple (T, error)
	if tuple, ok := call.Type().(*types.Tuple); ok {
		for i := 0; i < tuple.Len(); i++ {
			if isErrorType(tuple.At(i).Type()) {
				// Find ssa.Extract instructions referencing this tuple index
				for _, ref := range *call.Referrers() {
					if extract, ok := ref.(*ssa.Extract); ok && extract.Index == i {
						return extract, callName
					}
				}
				// If no Extract exists, the error was completely discarded!
				return call, callName
			}
		}
	}

	return nil, ""
}

func isErrorType(t types.Type) bool {
	if t == nil {
		return false
	}
	// Check if type implements error (has Error() string)
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name() == "error"
	}
	return strings.Contains(t.String(), "error")
}

func isErrorChecked(val ssa.Value) bool {
	if val == nil || val.Referrers() == nil {
		return false
	}

	for _, ref := range *val.Referrers() {
		switch r := ref.(type) {
		case *ssa.If:
			return true
		case *ssa.BinOp:
			if r.Referrers() != nil {
				for _, subRef := range *r.Referrers() {
					if _, ok := subRef.(*ssa.If); ok {
						return true
					}
				}
			}
		default:
			// Check recursively if this instruction feeds into an If or BinOp
			if refVal, ok := ref.(ssa.Value); ok && refVal.Referrers() != nil {
				for _, subRef := range *refVal.Referrers() {
					if _, ok := subRef.(*ssa.If); ok {
						return true
					}
					if binOp, ok := subRef.(*ssa.BinOp); ok && binOp.Referrers() != nil {
						for _, bRef := range *binOp.Referrers() {
							if _, ok := bRef.(*ssa.If); ok {
								return true
							}
						}
					}
				}
			}
		}
	}
	return false
}

func isSuccessTerminal(p cfg.ExecutionPath) bool {
	for _, ret := range p.ReturnValues {
		// A return with "nil" error or no Error constructor is considered success
		if ret == "nil" || (!strings.Contains(ret, "Error") && !strings.Contains(ret, "err")) {
			return true
		}
	}
	return false
}
