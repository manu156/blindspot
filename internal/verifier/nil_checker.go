package verifier

import (
	"context"
	"fmt"
	"go/token"
	"go/types"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/smt"
	"golang.org/x/tools/go/ssa"
)

// checkNilDereferences scans for pointer dereferences reachable with a nil pointer.
func checkNilDereferences(ctx context.Context, fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenTargets := make(map[string]bool)

	// Map block IDs to paths that traverse them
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
			ptrName, line, ptrVal := extractPointerAccess(fn, instr)
			if ptrName == "" || line == 0 {
				continue
			}

			cleanTarget := strings.TrimPrefix(ptrName, "*")
			// Only flag the first vulnerability per target expression
			if seenTargets[cleanTarget] {
				continue
			}

			// Check traversing paths for missing nil guard
			var vulnerablePaths []string
			var triggeringPayload map[string]any

			for _, path := range traversingPaths {
				if hasNilGuard(path.Conditions, ptrName) {
					continue
				}

				// Formulate SMT check: path.Conditions AND (ptr == nil)
				invariants := findRelationalInvariants(fn, ptrVal, path.Conditions)
				smtScript := buildNilCheckSMT(path.Conditions, ptrName, invariants)
				res, model, err := smt.CheckSATWithModel(ctx, smtScript)
				if err != nil || res != smt.Sat {
					// debug
					_ = err
				}
				if err == nil && res == smt.Sat {
					vulnerablePaths = append(vulnerablePaths, path.ID)
					if triggeringPayload == nil {
						triggeringPayload = synthesizeNilPayload(model, ptrName)
					}
				}
			}

			if len(vulnerablePaths) > 0 {
				seenTargets[cleanTarget] = true
				exposure, exposureReason := ResolveIssueExposure(fn, ptrVal, "nil_dereference")
				sev := SeverityCritical
				title := fmt.Sprintf("⚠️ Unhandled Nil Pointer: %s", cleanTarget)
				if exposure == ExposureUnshieldedAPI {
					sev = SeverityWarning
					title = fmt.Sprintf("Unshielded Exported Parameter/Receiver: %s", cleanTarget)
				} else if exposure == ExposureInternal {
					sev = SeverityWarning
				}

				issues = append(issues, Issue{
					ID:             fmt.Sprintf("blindspot_nil_%d", line),
					Category:       CategoryCrash,
					Type:           "nil_dereference",
					Confidence:     ConfidenceProven,
					Severity:       sev,
					Exposure:       exposure,
					ExposureReason: exposureReason,
					Title:          title,
					Description:    fmt.Sprintf("Pointer '%s' is dereferenced at line %d without a nil guard. Z3 formally proved an input exists where %s == nil reaches this line without failing any guard, causing a runtime panic.", cleanTarget, line, cleanTarget),
					Line:           line,
					Target:         cleanTarget,
					Remediation:    fmt.Sprintf("Add defensive guard at function entry: if %s == nil { return nil, errors.New(\"%s is required\") }", cleanTarget, cleanTarget),
					MockPayload:    triggeringPayload,
					PathIDs:        vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func extractPointerAccess(fn *ssa.Function, instr ssa.Instruction) (string, int, ssa.Value) {
	pos := instr.Pos()
	if !pos.IsValid() {
		return "", 0, nil
	}
	line := fn.Prog.Fset.Position(pos).Line

	var target string
	var targetVal ssa.Value
	switch v := instr.(type) {
	case *ssa.FieldAddr:
		if isGuaranteedNonNull(fn, v.X) {
			return "", 0, nil
		}
		// Alloc is stack-allocated memory (e.g. var x Struct), which is never nil
		if _, isAlloc := v.X.(*ssa.Alloc); !isAlloc && isPointer(v.X.Type()) {
			target = cfg.ResolveOperandName(v.X)
			targetVal = v.X
		}
	case *ssa.Field:
		if isGuaranteedNonNull(fn, v.X) {
			return "", 0, nil
		}
		if isPointer(v.X.Type()) {
			target = cfg.ResolveOperandName(v.X)
			targetVal = v.X
		}
	case *ssa.UnOp:
		// Only check explicit pointer dereferences (*ptr), not compiler SSA loads of struct fields or slice elements
		if v.Op == token.MUL && isPointer(v.X.Type()) {
			if isGuaranteedNonNull(fn, v.X) {
				return "", 0, nil
			}
			if _, isFieldAddr := v.X.(*ssa.FieldAddr); !isFieldAddr {
				if _, isIndexAddr := v.X.(*ssa.IndexAddr); !isIndexAddr {
					if _, isAlloc := v.X.(*ssa.Alloc); !isAlloc {
						target = cfg.ResolveOperandName(v.X)
						targetVal = v.X
					}
				}
			}
		}
	case *ssa.IndexAddr:
		if isGuaranteedNonNull(fn, v.X) {
			return "", 0, nil
		}
		// Slice indexing is checked by bounds checker; only check pointer-to-array
		if ptr, ok := v.X.Type().Underlying().(*types.Pointer); ok {
			if _, isArray := ptr.Elem().Underlying().(*types.Array); isArray {
				target = cfg.ResolveOperandName(v.X)
				targetVal = v.X
			}
		}
	}

	if target == "" || (strings.HasPrefix(target, "t") && !strings.Contains(target, ".")) {
		return "", 0, nil
	}
	return target, line, targetVal
}

func isPointer(t types.Type) bool {
	if t == nil {
		return false
	}
	_, isPtr := t.Underlying().(*types.Pointer)
	return isPtr
}

func isGuaranteedNonNull(fn *ssa.Function, val ssa.Value) bool {
	if val == nil {
		return false
	}
	// 1. Package-level globals and package functions are static data segment addresses, never nil
	if _, isGlobal := val.(*ssa.Global); isGlobal {
		return true
	}
	// 2. Unwrapped pointer base: stack allocation (*ssa.Alloc) or static Global is never nil
	root := unwrapPointerBase(val)
	if root != nil {
		if _, isAlloc := root.(*ssa.Alloc); isAlloc {
			return true
		}
		if _, isGlobal := root.(*ssa.Global); isGlobal {
			return true
		}
	}
	// 3. Parameter guaranteed non-nil by framework container contract (HTTP, RPC, CLI)
	if IsContainerInjectedParameter(fn, val) {
		return true
	}
	// 4. Receiver guaranteed non-nil by framework contract or package constructor
	if IsContractProtectedReceiver(fn, val) {
		return true
	}
	return false
}

func unwrapPointerBase(v ssa.Value) ssa.Value {
	visited := make(map[ssa.Value]bool)
	curr := v
	for curr != nil && !visited[curr] {
		visited[curr] = true
		switch u := curr.(type) {
		case *ssa.UnOp:
			if u.Op == token.MUL {
				if alloc, ok := u.X.(*ssa.Alloc); ok && alloc.Referrers() != nil {
					for _, ref := range *alloc.Referrers() {
						if store, ok := ref.(*ssa.Store); ok && store.Addr == alloc {
							curr = store.Val
							break
						}
					}
					if curr != u {
						continue
					}
				}
				curr = u.X
				continue
			}
			curr = u.X
		case *ssa.FieldAddr:
			curr = u.X
		case *ssa.ChangeType:
			curr = u.X
		case *ssa.ChangeInterface:
			curr = u.X
		case *ssa.MakeInterface:
			curr = u.X
		default:
			return curr
		}
	}
	return curr
}

func hasNilGuard(conditions []cfg.Condition, ptrName string) bool {
	clean := strings.TrimPrefix(ptrName, "*")
	for _, c := range conditions {
		lhsClean := strings.TrimPrefix(c.LHS, "*")
		// A guard for pointer X must test X == nil or X != nil directly,
		// NOT a nested subfield (e.g. X.Child != nil requires X to already be non-nil)
		if lhsClean == clean && (c.RHS == "nil" || strings.Contains(c.Source, "nil")) {
			return true
		}
	}
	return false
}

func findRelationalInvariants(fn *ssa.Function, ptrVal ssa.Value, pathConditions []cfg.Condition) []string {
	if ptrVal == nil {
		return nil
	}

	sumReg := GetActiveSummaryRegistry()
	if sumReg == nil || sumReg.Evaluator == nil {
		return nil
	}

	call, retIdx := traceCallSource(ptrVal)
	if call == nil {
		return nil
	}

	relSummary := sumReg.Evaluator.EvaluateCall(context.Background(), call, pathConditions)
	if relSummary == nil || !relSummary.NonNullIfErrNil[retIdx] {
		return nil
	}

	errVal := findCallErrorValue(call)
	if errVal == nil {
		return nil
	}

	ptrName := cfg.ResolveOperandName(ptrVal)
	cleanPtr := smt.SanitizeName(ptrName)
	errName := cfg.ResolveOperandName(errVal)
	cleanErr := smt.SanitizeName(errName)

	if cleanPtr == "" || cleanErr == "" {
		return nil
	}

	// Horn clause: either error occurred (cleanErr == true), or pointer is non-nil (cleanPtr_is_nil == false)
	inv := fmt.Sprintf("(declare-const %s Bool)\n(declare-const %s_is_nil Bool)\n(assert (or %s (not %s_is_nil)))",
		cleanErr, cleanPtr, cleanErr, cleanPtr)
	return []string{inv}
}

func traceCallSource(v ssa.Value) (*ssa.Call, int) {
	visited := make(map[ssa.Value]bool)
	curr := v
	for curr != nil && !visited[curr] {
		visited[curr] = true
		switch val := curr.(type) {
		case *ssa.Extract:
			if call, ok := val.Tuple.(*ssa.Call); ok {
				return call, val.Index
			}
			curr = val.Tuple
		case *ssa.Call:
			return val, 0
		case *ssa.UnOp:
			if val.Op == token.MUL {
				if alloc, ok := val.X.(*ssa.Alloc); ok && alloc.Referrers() != nil {
					for _, ref := range *alloc.Referrers() {
						if store, ok := ref.(*ssa.Store); ok && store.Addr == alloc {
							curr = store.Val
							break
						}
					}
					if curr != val {
						continue
					}
				}
				curr = val.X
				continue
			}
			curr = val.X
		case *ssa.ChangeType:
			curr = val.X
		case *ssa.ChangeInterface:
			curr = val.X
		case *ssa.MakeInterface:
			curr = val.X
		default:
			return nil, -1
		}
	}
	return nil, -1
}

func findCallErrorValue(call *ssa.Call) ssa.Value {
	if call == nil {
		return nil
	}
	if call.Referrers() != nil {
		for _, ref := range *call.Referrers() {
			if ext, ok := ref.(*ssa.Extract); ok {
				if strings.Contains(ext.Type().String(), "error") {
					return ext
				}
			}
		}
	}
	if call.Block() != nil {
		for _, instr := range call.Block().Instrs {
			if ext, ok := instr.(*ssa.Extract); ok && ext.Tuple == call {
				if strings.Contains(ext.Type().String(), "error") {
					return ext
				}
			}
		}
	}
	if strings.Contains(call.Type().String(), "error") {
		return call
	}
	return nil
}

func buildNilCheckSMT(conditions []cfg.Condition, ptrName string, invariants []string) string {
	script := smt.TranslateWithInvariants(conditions, invariants)
	script = strings.TrimSpace(script)
	script = strings.TrimSuffix(script, "(check-sat)")
	script = strings.TrimSpace(script)

	// Append nil assertion
	cleanVar := smt.SanitizeName(ptrName)

	var b strings.Builder
	b.WriteString(script)
	b.WriteString("\n")
	// Declare the is_nil bool if not present
	if !strings.Contains(script, cleanVar+"_is_nil") {
		b.WriteString(fmt.Sprintf("(declare-const %s_is_nil Bool)\n", cleanVar))
	}
	b.WriteString(fmt.Sprintf("(assert %s_is_nil)\n", cleanVar))
	b.WriteString("(check-sat)\n(get-model)\n")
	return b.String()
}

func synthesizeNilPayload(model map[string]string, ptrName string) map[string]any {
	payload := make(map[string]any)
	clean := strings.TrimPrefix(ptrName, "*")

	payload[clean] = nil
	for k, v := range model {
		if strings.HasSuffix(k, "_is_nil") {
			continue
		}
		cleanKey := strings.ReplaceAll(k, "_", ".")
		payload[cleanKey] = v
	}
	return payload
}
