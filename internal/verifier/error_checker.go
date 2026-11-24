package verifier

import (
	"fmt"
	"go/token"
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
			if isErrorChecked(errValue) || isErrorPropagated(fn, errValue) || isErrorPropagated(fn, call) {
				continue
			}

			// Find paths that execute this call and reach a successful return (nil error)
			var vulnerablePaths []string
			for _, p := range traversingPaths {
				// If this path returns the error produced by this call, it is being propagated
				isPropagated := false
				for _, ret := range p.ReturnValues {
					if ret == call.Name() ||
						(errValue != nil && ret == errValue.Name()) ||
						ret == cfg.ResolveOperandName(call) ||
						(errValue != nil && ret == cfg.ResolveOperandName(errValue)) {
						isPropagated = true
						break
					}
				}
				if !isPropagated && isSuccessTerminal(p) {
					vulnerablePaths = append(vulnerablePaths, p.ID)
				}
			}

			if len(vulnerablePaths) > 0 {
				seenCalls[callKey] = true
				exposure, exposureReason := ResolveIssueExposure(fn, nil, "unchecked_error")

				issues = append(issues, Issue{
					ID:             fmt.Sprintf("blindspot_err_%d", line),
					Category:       CategoryCorrectness,
					Type:           "unchecked_error",
					Confidence:     ConfidenceProven,
					Severity:       SeverityHigh,
					Exposure:       exposure,
					ExposureReason: exposureReason,
					Title:          fmt.Sprintf("⚠️ Unchecked Error: %s()", callName),
					Description:    fmt.Sprintf("Call to %s() at line %d returns an error, but the returned error is never checked before reaching a successful return.", callName, line),
					Line:           line,
					Target:         callName,
					Remediation:    fmt.Sprintf("Add check: if err != nil { return nil, fmt.Errorf(\"%s failed: %%w\", err) }", callName),
					PathIDs:        vulnerablePaths,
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
	var pkgPath string
	if callCommon.StaticCallee() != nil {
		callName = callCommon.StaticCallee().Name()
		if callCommon.StaticCallee().Pkg != nil && callCommon.StaticCallee().Pkg.Pkg != nil {
			pkgPath = callCommon.StaticCallee().Pkg.Pkg.Path()
		}
	} else if callCommon.Method != nil {
		callName = callCommon.Method.Name()
		if callCommon.Method.Pkg() != nil {
			pkgPath = callCommon.Method.Pkg().Path()
		}
	} else if callCommon.Value != nil {
		callName = callCommon.Value.Name()
	}

	// 1. Declarative library contracts (e.g. fmt.Println, fmt.Printf -> ignore_error: true)
	reg := GetActiveRegistry()
	if reg != nil && reg.IsIgnoredErrorCall(pkgPath, callName) {
		return nil, ""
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
		case *ssa.Return:
			// Error is returned/propagated to caller
			return true
		case *ssa.BinOp:
			if r.Referrers() != nil {
				for _, subRef := range *r.Referrers() {
					if _, ok := subRef.(*ssa.If); ok {
						return true
					}
					if _, ok := subRef.(*ssa.Return); ok {
						return true
					}
				}
			}
		default:
			// Check recursively if this instruction feeds into an If, Return, or BinOp
			if refVal, ok := ref.(ssa.Value); ok && refVal.Referrers() != nil {
				for _, subRef := range *refVal.Referrers() {
					if _, ok := subRef.(*ssa.If); ok {
						return true
					}
					if _, ok := subRef.(*ssa.Return); ok {
						return true
					}
					if binOp, ok := subRef.(*ssa.BinOp); ok && binOp.Referrers() != nil {
						for _, bRef := range *binOp.Referrers() {
							if _, ok := bRef.(*ssa.If); ok {
								return true
							}
							if _, ok := bRef.(*ssa.Return); ok {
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

func isErrorPropagated(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil {
		return false
	}
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			if ret, ok := instr.(*ssa.Return); ok {
				for _, res := range ret.Results {
					if res == val {
						return true
					}
					if ext, ok := res.(*ssa.Extract); ok && ext.Tuple == val {
						return true
					}
					// Handle defer returns: *t0 = val; ... t7 = *t0; return t7
					if unOp, ok := res.(*ssa.UnOp); ok && unOp.Op == token.MUL {
						if alloc, ok := unOp.X.(*ssa.Alloc); ok && alloc.Referrers() != nil {
							for _, ref := range *alloc.Referrers() {
								if store, ok := ref.(*ssa.Store); ok && store.Val == val {
									return true
								}
							}
						}
					}
				}
			}
		}
	}
	return false
}
