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
				// Path-sensitive store forwarding: check if pointer was loaded from a local cell on this path
				effectiveVal := ptrVal
				if isPathSafe, reachingVal := checkPathReachingValue(fn, path, instr, ptrVal); isPathSafe {
					continue
				} else if reachingVal != nil {
					effectiveVal = reachingVal
				}

				if hasNilGuard(path.Conditions, effectiveVal, ptrName) {
					continue
				}

				// Formulate SMT check: path.Conditions AND (ptr == nil)
				invariants := findRelationalInvariants(fn, effectiveVal, path.Conditions)
				smtScript := buildNilCheckSMT(path.Conditions, effectiveVal, ptrName, invariants)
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
		root := unwrapFieldAddrRoot(v.X)
		if isGuaranteedNonNull(fn, root) {
			return "", 0, nil
		}
		// Alloc is stack-allocated memory (e.g. var x Struct), which is never nil
		if _, isAlloc := root.(*ssa.Alloc); !isAlloc && isPointer(root.Type()) {
			target = cfg.ResolveOperandName(root)
			targetVal = root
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

// unwrapFieldAddrRoot unwraps a chain of *ssa.FieldAddr to find the root base value.
// In Go, computing &base.Field produces an interior pointer (base + offset).
// When accessing embedded value structs (e.g. req.CanAdd where QuestionPermission is embedded by value),
// Go SSA generates a chain of *ssa.FieldAddr without intermediate memory loads.
// The entire chain dereferences the root base object; interior addresses cannot be independently nil.
func unwrapFieldAddrRoot(v ssa.Value) ssa.Value {
	curr := v
	for {
		switch u := curr.(type) {
		case *ssa.FieldAddr:
			curr = u.X
		case *ssa.ChangeType:
			curr = u.X
		case *ssa.ChangeInterface:
			curr = u.X
		default:
			return curr
		}
	}
}

func isGuaranteedNonNull(fn *ssa.Function, val ssa.Value) bool {
	if val == nil {
		return false
	}
	curr := val
	for {
		switch u := curr.(type) {
		case *ssa.ChangeType:
			curr = u.X
		case *ssa.ChangeInterface:
			curr = u.X
		default:
			goto done
		}
	}
done:
	// 1. Package-level globals and package functions are static data segment addresses, never nil
	if _, isGlobal := curr.(*ssa.Global); isGlobal {
		return true
	}
	// 2. Direct object allocation (*ssa.Alloc of non-pointer type, e.g. new(Struct) or var s Struct) is never nil
	if isDirectObjectAlloc(curr) {
		return true
	}
	// 3. Interior pointer of a guaranteed non-null base struct:
	// In Go, computing &base.Field produces an interior pointer (base + offset).
	// If base is guaranteed non-null, its interior address cannot be nil.
	if fa, isFieldAddr := curr.(*ssa.FieldAddr); isFieldAddr {
		return isGuaranteedNonNull(fn, fa.X)
	}
	// 4. Parameter guaranteed non-nil by framework container contract (HTTP, RPC, CLI)
	if IsContainerInjectedParameter(fn, curr) {
		return true
	}
	// 5. Receiver guaranteed non-nil by framework contract or package constructor
	if IsContractProtectedReceiver(fn, curr) {
		return true
	}
	// 6. Function return value guaranteed non-nil across all paths (e.g. constructor or allocator with no error return)
	if call, retIdx := traceCallSource(curr); call != nil {
		if sumReg := GetActiveSummaryRegistry(); sumReg != nil && sumReg.Evaluator != nil {
			relSummary := sumReg.Evaluator.EvaluateCall(context.Background(), call, nil)
			if relSummary != nil && relSummary.NonNullIfErrNil[retIdx] {
				if errVal := findCallErrorValue(call); errVal == nil {
					return true
				}
			}
		}
	}
	return false
}

// isDirectObjectAlloc returns true if v is an allocation of a non-pointer object (e.g. struct, array, basic type).
// The memory address of such an allocation is guaranteed non-nil by the Go runtime.
// Variable storage cells (type **T) return false because the value stored inside them can be nil.
func isDirectObjectAlloc(v ssa.Value) bool {
	if v == nil {
		return false
	}
	curr := v
	for {
		switch u := curr.(type) {
		case *ssa.ChangeType:
			curr = u.X
		case *ssa.ChangeInterface:
			curr = u.X
		default:
			goto done
		}
	}
done:
	alloc, ok := curr.(*ssa.Alloc)
	if !ok {
		return false
	}
	ptr, ok := alloc.Type().Underlying().(*types.Pointer)
	if !ok {
		return false
	}
	// If ptr.Elem() is a pointer, alloc is a cell (**T) holding a pointer variable, not the object itself.
	_, elemIsPtr := ptr.Elem().Underlying().(*types.Pointer)
	return !elemIsPtr
}

// isConstNil returns true if v is an explicit nil constant.
func isConstNil(v ssa.Value) bool {
	if v == nil {
		return false
	}
	if c, ok := v.(*ssa.Const); ok && c.IsNil() {
		return true
	}
	return false
}

// extractAddrFromLoad inspects v to determine if it is a load (*addr) from a local variable storage cell (*ssa.Alloc) or field address (*ssa.FieldAddr).
func extractAddrFromLoad(v ssa.Value) ssa.Value {
	curr := v
	for curr != nil {
		switch u := curr.(type) {
		case *ssa.ChangeType:
			curr = u.X
		case *ssa.ChangeInterface:
			curr = u.X
		case *ssa.MakeInterface:
			curr = u.X
		case *ssa.Slice:
			curr = u.X
		case *ssa.UnOp:
			if u.Op == token.MUL {
				if alloc, ok := u.X.(*ssa.Alloc); ok {
					return alloc
				}
				if fa, ok := u.X.(*ssa.FieldAddr); ok {
					return fa
				}
			}
			return nil
		default:
			return nil
		}
	}
	return nil
}

// extractCellFromLoad inspects v to determine if it is a load (*cell) from a local variable storage cell (*ssa.Alloc).
func extractCellFromLoad(v ssa.Value) *ssa.Alloc {
	addr := extractAddrFromLoad(v)
	if alloc, ok := addr.(*ssa.Alloc); ok {
		return alloc
	}
	return nil
}

// valueContainsCell checks whether val references cell directly or through interface/type conversions.
func valueContainsCell(val ssa.Value, cell ssa.Value) bool {
	if val == nil || cell == nil {
		return false
	}
	if val == cell {
		return true
	}
	if fa, ok := cell.(*ssa.FieldAddr); ok && val == fa.X {
		return true
	}
	switch u := val.(type) {
	case *ssa.MakeInterface:
		return valueContainsCell(u.X, cell)
	case *ssa.ChangeType:
		return valueContainsCell(u.X, cell)
	case *ssa.ChangeInterface:
		return valueContainsCell(u.X, cell)
	case *ssa.Slice:
		return valueContainsCell(u.X, cell)
	}
	return false
}

// isCellEscaped checks if instr passes cell by address to an external call or stores its address.
func isCellEscaped(instr ssa.Instruction, cell ssa.Value) bool {
	switch v := instr.(type) {
	case ssa.CallInstruction:
		callCommon := v.Common()
		if callCommon == nil {
			return false
		}
		for _, arg := range callCommon.Args {
			if valueContainsCell(arg, cell) {
				return true
			}
		}
	case *ssa.Store:
		// If cell itself is stored into another memory location (e.g. *heapPtr = cell)
		if valueContainsCell(v.Val, cell) {
			return true
		}
	case *ssa.Send:
		if valueContainsCell(v.X, cell) {
			return true
		}
	}
	return false
}

// ResolveReachingValue traces backwards from targetInstr along the execution path
// to find the most recent value stored into targetAddr (*ssa.Alloc or *ssa.FieldAddr).
// Returns:
//   reachingVal: the stored value, or nil if uninitialized
//   ok: true if reaching value was found or cell was uninitialized; false if cell escaped
func ResolveReachingValue(fn *ssa.Function, path cfg.ExecutionPath, targetInstr ssa.Instruction, targetAddr ssa.Value) (ssa.Value, bool) {
	if targetAddr == nil || targetInstr == nil || len(path.BlockIDs) == 0 {
		return nil, false
	}

	targetBlock := targetInstr.Block()
	if targetBlock == nil {
		return nil, false
	}

	targetIdxInPath := -1
	for i := len(path.BlockIDs) - 1; i >= 0; i-- {
		if path.BlockIDs[i] == targetBlock.Index {
			targetIdxInPath = i
			break
		}
	}
	if targetIdxInPath < 0 {
		return nil, false
	}

	for pIdx := targetIdxInPath; pIdx >= 0; pIdx-- {
		bID := path.BlockIDs[pIdx]
		if bID < 0 || bID >= len(fn.Blocks) {
			continue
		}
		b := fn.Blocks[bID]
		if b == nil {
			continue
		}

		startInstrIdx := len(b.Instrs) - 1
		if pIdx == targetIdxInPath {
			for i, instr := range b.Instrs {
				if instr == targetInstr {
					startInstrIdx = i - 1
					break
				}
			}
		}

		for i := startInstrIdx; i >= 0; i-- {
			instr := b.Instrs[i]

			if store, ok := instr.(*ssa.Store); ok {
				if isSameMemoryLocation(store.Addr, targetAddr) {
					return store.Val, true
				}
			}

			if isCellEscaped(instr, targetAddr) {
				return nil, false
			}
		}
	}

	// Traversed back to entry without any store -> cell holds zero value (nil for pointers)
	return nil, true
}

// resolvePhiOnPath selects the edge value corresponding to the predecessor block on path.
func resolvePhiOnPath(phi *ssa.Phi, path cfg.ExecutionPath) ssa.Value {
	if phi == nil || phi.Block() == nil || len(path.BlockIDs) < 2 {
		return nil
	}
	phiBlockIdx := phi.Block().Index
	for i := len(path.BlockIDs) - 1; i >= 1; i-- {
		if path.BlockIDs[i] == phiBlockIdx {
			predID := path.BlockIDs[i-1]
			for k, pred := range phi.Block().Preds {
				if pred.Index == predID && k < len(phi.Edges) {
					return phi.Edges[k]
				}
			}
		}
	}
	return nil
}

// checkPathReachingValue performs path-sensitive store forwarding for ptrVal loaded from a cell
// or resolved from an SSA Phi node.
// If reaching value is a direct object allocation, returns (true, reachingVal) indicating safe.
// If reaching value is an explicit nil or other SSA value, returns (false, reachingVal).
func checkPathReachingValue(fn *ssa.Function, path cfg.ExecutionPath, instr ssa.Instruction, ptrVal ssa.Value) (bool, ssa.Value) {
	// Case 1: ptrVal is an SSA Phi node
	if phi, ok := ptrVal.(*ssa.Phi); ok {
		edgeVal := resolvePhiOnPath(phi, path)
		if edgeVal != nil {
			if isDirectObjectAlloc(edgeVal) {
				return true, edgeVal
			}
			if isConstNil(edgeVal) {
				return false, edgeVal
			}
			return false, edgeVal
		}
	}

	// Case 2: ptrVal was loaded from a local memory cell (*ssa.Alloc) or struct field (*ssa.FieldAddr)
	addr := extractAddrFromLoad(ptrVal)
	if addr == nil {
		return false, nil
	}

	reachingVal, ok := ResolveReachingValue(fn, path, instr, addr)
	if !ok {
		// Could not determine reaching value (e.g. cell escaped to call)
		return false, nil
	}

	if reachingVal == nil {
		// Cell was uninitialized on this path -> nil
		return false, nil
	}

	if isDirectObjectAlloc(reachingVal) {
		return true, reachingVal
	}

	if isConstNil(reachingVal) {
		return false, reachingVal
	}

	return false, reachingVal
}

func hasNilGuard(conditions []cfg.Condition, ptrVal ssa.Value, ptrName string) bool {
	ptrSym := ""
	if ptrVal != nil {
		ptrSym = cfg.ValueSymbol(ptrVal)
	}

	clean := strings.TrimPrefix(ptrName, "*")
	for _, c := range conditions {
		isGuardingPtr := false

		// 1. Exact SSA Value pointer identity
		if ptrVal != nil && c.LHSValue != nil && c.LHSValue == ptrVal {
			isGuardingPtr = true
		} else if ptrSym != "" && c.LHSSymbol == ptrSym {
			// 2. Canonical SMT symbol identity
			isGuardingPtr = true
		} else {
			// 3. Fallback: string matching
			lhsClean := strings.TrimPrefix(c.LHS, "*")
			if lhsClean == clean {
				isGuardingPtr = true
			}
		}

		if !isGuardingPtr {
			continue
		}

		// A guard for pointer X must test X == nil or X != nil directly,
		// NOT a nested subfield (e.g. X.Child != nil requires X to already be non-nil)
		if c.RHS == "nil" || c.RHSSymbol == "nil" || strings.Contains(c.Source, "nil") {
			if c.Op == "!=" || c.Op == "NEQ" {
				return true
			}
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

	ptrSym := cfg.ValueSymbol(ptrVal)
	if ptrSym == "" {
		ptrSym = smt.SanitizeName(cfg.ResolveOperandName(ptrVal))
	}
	cleanPtr := smt.SanitizeName(ptrSym)
	if cleanPtr == "" {
		return nil
	}

	errVal := findCallErrorValue(call)
	if errVal == nil {
		// Single return value or function with no error return: pointer is unconditionally non-nil
		inv := fmt.Sprintf("(declare-const %s_is_nil Bool)\n(assert (not %s_is_nil))", cleanPtr, cleanPtr)
		return []string{inv}
	}

	errSym := cfg.ValueSymbol(errVal)
	if errSym == "" {
		errSym = smt.SanitizeName(cfg.ResolveOperandName(errVal))
	}
	cleanErr := smt.SanitizeName(errSym)

	if cleanErr == "" {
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

func buildNilCheckSMT(conditions []cfg.Condition, ptrVal ssa.Value, ptrName string, invariants []string) string {
	script := smt.TranslateWithInvariants(conditions, invariants)
	script = strings.TrimSpace(script)
	script = strings.TrimSuffix(script, "(check-sat)")
	script = strings.TrimSpace(script)

	cleanVar := ""
	if ptrVal != nil {
		cleanVar = cfg.ValueSymbol(ptrVal)
	}
	if cleanVar == "" {
		cleanVar = smt.SanitizeName(ptrName)
	}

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
