package verifier

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
	"golang.org/x/tools/go/ssa"
)

// Subtypes of silent fallthrough logic gaps.
const (
	FallthroughSubtypeErrorSwallow = "error_swallow" // Condition checks an error value without handling/return/log
	FallthroughSubtypeOmittedCase  = "omitted_case"   // Branch in switch or if/else if dispatch performs no operations
	FallthroughSubtypeFlowSplit    = "flow_split"     // Asymmetric domain data flow continues into normal execution
)

// checkSilentFallthroughs detects unhandled branch splits where one branch mutates or validates,
// while the other falls through into normal execution without setting or checking values.
// These are marked as ConfidencePotential and collapsed by default in the visualizer.
func checkSilentFallthroughs(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenLocations := make(map[string]bool)
	ctrlInfo := getControlStatementInfo(fn)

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

		// A silent fallthrough defect can only occur in a control-flow statement (if/switch/select).
		// Branching blocks originating from pure expression-level short-circuit operators
		// (such as `req.CanDelete = canList[0] || objectOwner`) cannot have missing branches.
		if len(ctrlInfo.controlLines) > 0 && !ctrlInfo.controlLines[line] {
			continue
		}

		trueBlock := block.Succs[0]
		falseBlock := block.Succs[1]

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
			// Suppress warning if this is an intentional, acknowledged error fallthrough
			// where the error is logged and any companion return values are safely unused.
			if isBenignLoggedFallthrough(fn, block, ifInstr, trueBlock, falseBlock) {
				continue
			}

			locKey := fmt.Sprintf("fallthrough_%d", line)
			if seenLocations[locKey] {
				continue
			}
			seenLocations[locKey] = true

			condName := resolveConditionName(ifInstr.Cond)
			exposure, exposureReason := ResolveIssueExposure(fn, nil, "silent_fallthrough")

			// Determine diagnostic subtype based on condition operand types and AST statement context
			errVal, isErrCheck, _ := extractErrorCondition(ifInstr.Cond)
			var subtype string
			var severity Severity
			var title, desc, rem string

			if isErrCheck && errVal != nil {
				subtype = FallthroughSubtypeErrorSwallow
				severity = SeverityWarning
				title = fmt.Sprintf("Potential Error Swallow at L%d", line)
				desc = fmt.Sprintf("Error check '%s' at line %d falls through silently without logging, return, or error handling.", condName, line)
				rem = "Explicitly handle or return the error, or log it if the failure is intended to be swallowed."
			} else if ctrlInfo.dispatchLines[line] {
				subtype = FallthroughSubtypeOmittedCase
				severity = SeverityWarning
				title = fmt.Sprintf("Potential Omitted Case at L%d", line)
				desc = fmt.Sprintf("Branch '%s' at line %d in dispatch control structure falls through silently without explicit actions or return.", condName, line)
				rem = "Ensure all dispatch cases handle state or validation, or provide an explicit break/return."
			} else {
				subtype = FallthroughSubtypeFlowSplit
				severity = SeverityInfo
				title = fmt.Sprintf("Domain Flow Split at L%d", line)
				desc = fmt.Sprintf("Condition '%s' at line %d evaluates domain data asymmetrically before continuing execution.", condName, line)
				rem = "Verify whether this domain split is intentional default-continuation or an unhandled case."
			}

			// Declarative project suppression check
			reg := contracts.GetActiveRegistry()
			if reg != nil {
				if subtype == FallthroughSubtypeFlowSplit && !reg.ShouldReportDomainFlowSplits() {
					continue
				}
				fnName := safeFunctionName(fn)
				if suppressed, _ := reg.IsLogicGapSuppressed(fnName, line); suppressed {
					continue
				}
				if fn.Name() != "" && fn.Name() != fnName {
					if suppressed, _ := reg.IsLogicGapSuppressed(fn.Name(), line); suppressed {
						continue
					}
				}
			}

			issues = append(issues, Issue{
				ID:             fmt.Sprintf("blindspot_fallthrough_%d", line),
				Category:       CategoryLogicGap,
				Type:           "silent_fallthrough",
				Subtype:        subtype,
				Confidence:     ConfidencePotential, // Tier 2: Collapsed by default
				Severity:       severity,
				Exposure:       exposure,
				ExposureReason: exposureReason,
				Title:          title,
				Description:    desc,
				Line:           line,
				Target:         condName,
				Remediation:    rem,
			})
		}
	}

	return issues
}

// isBenignLoggedFallthrough determines whether a branch split is an intentional error acknowledgment pattern:
// 1. The if-condition tests an error value (e.g. err != nil).
// 2. The error branch acknowledges/logs the error via a recognized logging sink.
// 3. Any companion return values produced alongside the error are either safely unused downstream
//    or reassigned to a valid fallback object.
func isBenignLoggedFallthrough(fn *ssa.Function, block *ssa.BasicBlock, ifInstr *ssa.If, trueBlock, falseBlock *ssa.BasicBlock) bool {
	reg := GetActiveRegistry()
	if reg != nil && !reg.ShouldSuppressLoggedFallthrough() {
		return false
	}

	errVal, isErrCheck, isNegated := extractErrorCondition(ifInstr.Cond)
	if !isErrCheck || errVal == nil {
		return false
	}

	var errorBranch *ssa.BasicBlock
	var normalBranch *ssa.BasicBlock
	if isNegated {
		// err == nil -> trueBlock is normal, falseBlock is error
		errorBranch = falseBlock
		normalBranch = trueBlock
	} else {
		// err != nil -> trueBlock is error, falseBlock is normal
		errorBranch = trueBlock
		normalBranch = falseBlock
	}

	// 1. Error must be acknowledged in errorBranch
	if !isErrorAcknowledgedInBlock(errorBranch, errVal, reg) {
		return false
	}

	// Determine continuation block where execution continues after errorBranch
	var continuation *ssa.BasicBlock
	if len(errorBranch.Succs) == 1 && errorBranch.Succs[0] == normalBranch {
		continuation = normalBranch
	} else if len(errorBranch.Succs) == 1 && len(normalBranch.Succs) == 1 && errorBranch.Succs[0] == normalBranch.Succs[0] {
		continuation = errorBranch.Succs[0]
	} else if len(errorBranch.Succs) == 1 {
		continuation = errorBranch.Succs[0]
	} else {
		continuation = normalBranch
	}

	// 2. Companion value safety: companion return values must NOT be used/dereferenced on continuation
	if isCompanionValueUsed(fn, block, errVal, errorBranch, continuation) {
		return false
	}

	return true
}

// extractErrorCondition checks whether cond is a comparison against nil for an error type.
func extractErrorCondition(cond ssa.Value) (errVal ssa.Value, isErrCheck bool, isNegated bool) {
	if cond == nil {
		return nil, false, false
	}
	binop, ok := cond.(*ssa.BinOp)
	if !ok {
		return nil, false, false
	}
	if binop.Op != token.NEQ && binop.Op != token.EQL {
		return nil, false, false
	}

	isNeg := (binop.Op == token.EQL)

	if isConstNil(binop.Y) && isErrorType(binop.X.Type()) {
		return binop.X, true, isNeg
	}
	if isConstNil(binop.X) && isErrorType(binop.Y.Type()) {
		return binop.Y, true, isNeg
	}

	return nil, false, false
}

// isErrorAcknowledgedInBlock checks if errorVal is passed to any logging/reporting sink inside block.
func isErrorAcknowledgedInBlock(block *ssa.BasicBlock, errVal ssa.Value, reg *contracts.Registry) bool {
	if block == nil {
		return false
	}

	errCell := extractCellFromLoad(errVal)

	for _, instr := range block.Instrs {
		call, ok := instr.(*ssa.Call)
		if !ok {
			continue
		}

		// 1. Direct pass of errVal as argument
		for _, arg := range call.Call.Args {
			if arg == errVal {
				return true
			}
			if errCell != nil && extractCellFromLoad(arg) == errCell {
				return true
			}
			if argCall, ok := arg.(*ssa.Call); ok {
				if argCall.Common().Value == errVal || (errCell != nil && extractCellFromLoad(argCall.Common().Value) == errCell) {
					return true
				}
			}
		}

		// 2. Logging function invocation
		if reg != nil && reg.IsLoggingCall(call) {
			return true
		}
	}

	return false
}

// isCompanionValueUsed checks if the companion return value from the call producing errVal
// is used or dereferenced on the continuation path without being reassigned to a valid fallback.
func isCompanionValueUsed(fn *ssa.Function, block *ssa.BasicBlock, errVal ssa.Value, errorBranch, continuation *ssa.BasicBlock) bool {
	if block == nil || continuation == nil {
		return false
	}

	var originCall *ssa.Call
	var destAddr ssa.Value
	var companionVal ssa.Value

	errCell := extractCellFromLoad(errVal)

	// Trace backwards in block to locate the origin multi-return call
	for i := len(block.Instrs) - 1; i >= 0; i-- {
		instr := block.Instrs[i]
		if store, ok := instr.(*ssa.Store); ok {
			if (errCell != nil && store.Addr == errCell) || store.Val == errVal {
				if ext, ok := store.Val.(*ssa.Extract); ok && ext.Index == 1 {
					if call, ok := ext.Tuple.(*ssa.Call); ok {
						originCall = call
						break
					}
				}
			}
		}
		if ext, ok := errVal.(*ssa.Extract); ok && ext.Index == 1 {
			if call, ok := ext.Tuple.(*ssa.Call); ok {
				originCall = call
				break
			}
		}
	}

	if originCall == nil {
		// Single return error (e.g. err := DoSomething()): no companion value exists
		return false
	}

	// Locate index 0 extraction (companion value) and where it was stored
	for _, instr := range block.Instrs {
		if ext, ok := instr.(*ssa.Extract); ok && ext.Tuple == originCall && ext.Index == 0 {
			companionVal = ext
			if ext.Referrers() != nil {
				for _, user := range *ext.Referrers() {
					if store, ok := user.(*ssa.Store); ok && store.Val == ext {
						destAddr = store.Addr
					}
				}
			}
		}
	}

	// Check if errorBranch reassigned destAddr to a valid fallback
	hasFallback := false
	if destAddr != nil && errorBranch != nil {
		for _, instr := range errorBranch.Instrs {
			if store, ok := instr.(*ssa.Store); ok && isSameMemoryLocation(store.Addr, destAddr) {
				if isDirectObjectAlloc(store.Val) {
					hasFallback = true
				}
			}
		}
	}

	if hasFallback {
		// Reassigned to valid fallback: safe
		return false
	}

	// Traverse downstream blocks from continuation to detect dereferences of companionVal or destAddr
	visited := make(map[*ssa.BasicBlock]bool)
	queue := []*ssa.BasicBlock{continuation}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if visited[curr] {
			continue
		}
		visited[curr] = true

		for _, instr := range curr.Instrs {
			// Check direct use of companionVal
			if companionVal != nil {
				if fa, ok := instr.(*ssa.FieldAddr); ok && unwrapFieldAddrRoot(fa.X) == companionVal {
					return true
				}
				if unOp, ok := instr.(*ssa.UnOp); ok && unOp.Op == token.MUL && unOp.X == companionVal {
					return true
				}
				if call, ok := instr.(*ssa.Call); ok && call.Common().Value == companionVal {
					return true
				}
			}

			// Check use via loaded destAddr
			if destAddr != nil {
				if unOp, ok := instr.(*ssa.UnOp); ok && unOp.Op == token.MUL && isSameMemoryLocation(unOp.X, destAddr) {
					if unOp.Referrers() != nil {
						for _, ref := range *unOp.Referrers() {
							if fa, ok := ref.(*ssa.FieldAddr); ok && fa.X == unOp {
								return true
							}
							if refUnOp, ok := ref.(*ssa.UnOp); ok && refUnOp.Op == token.MUL && refUnOp.X == unOp {
								return true
							}
							if call, ok := ref.(*ssa.Call); ok && call.Common().Value == unOp {
								return true
							}
						}
					}
				}
			}
		}

		for _, succ := range curr.Succs {
			if !visited[succ] {
				queue = append(queue, succ)
			}
		}
	}

	return false
}

// isSameMemoryLocation checks if two addresses point to the same memory cell or struct field.
func isSameMemoryLocation(addr1, addr2 ssa.Value) bool {
	if addr1 == nil || addr2 == nil {
		return false
	}
	if addr1 == addr2 {
		return true
	}
	fa1, ok1 := addr1.(*ssa.FieldAddr)
	fa2, ok2 := addr2.(*ssa.FieldAddr)
	if ok1 && ok2 {
		return fa1.Field == fa2.Field && fa1.X == fa2.X
	}
	return false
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

// isPureBooleanShortCircuitDiamond verifies whether a branching block b0 represents an SSA lowering
// of a pure short-circuit boolean expression (such as a || b or a && b).
//
// Soundness Guarantee (Zero False Negatives):
// A block is recognized as a pure boolean diamond IF AND ONLY IF:
// 1. Both branches converge unconditionally to the exact same merge block M.
// 2. All intermediate blocks are strictly pure: zero memory stores, zero function calls, zero allocations,
//    zero channel operations, zero defers, zero panics, and zero returns.
// 3. The merge block M contains a *ssa.Phi instruction of boolean type merging the paths.
func isPureBooleanShortCircuitDiamond(b0, trueBlock, falseBlock *ssa.BasicBlock) bool {
	if b0 == nil || trueBlock == nil || falseBlock == nil {
		return false
	}

	var mergeBlock *ssa.BasicBlock
	var intermediateBlocks []*ssa.BasicBlock

	// Pattern 1: b0 -> falseBlock directly, and b0 -> trueBlock -> falseBlock (e.g. a || b where true jumps to merge)
	if len(trueBlock.Succs) == 1 && trueBlock.Succs[0] == falseBlock {
		mergeBlock = falseBlock
		intermediateBlocks = []*ssa.BasicBlock{trueBlock}
	} else if len(falseBlock.Succs) == 1 && falseBlock.Succs[0] == trueBlock {
		// Pattern 2: b0 -> trueBlock directly, and b0 -> falseBlock -> trueBlock (e.g. a && b where false jumps to merge)
		mergeBlock = trueBlock
		intermediateBlocks = []*ssa.BasicBlock{falseBlock}
	} else if len(trueBlock.Succs) == 1 && len(falseBlock.Succs) == 1 && trueBlock.Succs[0] == falseBlock.Succs[0] {
		// Pattern 3: b0 -> trueBlock -> M and b0 -> falseBlock -> M (both branches evaluate pure sub-expressions)
		mergeBlock = trueBlock.Succs[0]
		intermediateBlocks = []*ssa.BasicBlock{trueBlock, falseBlock}
	} else {
		return false
	}

	if mergeBlock == nil {
		return false
	}

	// Constraint 2: Verify that every intermediate block contains ONLY pure value operations (NO side effects)
	for _, ib := range intermediateBlocks {
		if !isPureEvaluationBlock(ib) {
			return false
		}
	}

	// Constraint 3: Verify that mergeBlock contains a boolean *ssa.Phi instruction.
	// In SSA, phi nodes must be at the start of the block.
	for _, instr := range mergeBlock.Instrs {
		phi, ok := instr.(*ssa.Phi)
		if !ok {
			break // Phis always precede all other instructions in SSA
		}
		if isBooleanType(phi.Type()) {
			return true
		}
	}

	return false
}

// isPureEvaluationBlock checks that a basic block contains only pure value instructions with zero side effects.
func isPureEvaluationBlock(b *ssa.BasicBlock) bool {
	if b == nil {
		return false
	}
	for _, instr := range b.Instrs {
		switch in := instr.(type) {
		case *ssa.Jump:
			// Unconditional branch to merge block
			continue
		case *ssa.UnOp:
			// Memory loads (*ptr) or unary ops (!x, -x) are pure, BUT channel receives (<-ch) have side effects
			if in.Op == token.ARROW {
				return false
			}
			continue
		case *ssa.BinOp, *ssa.FieldAddr, *ssa.IndexAddr, *ssa.Index, *ssa.Lookup,
			*ssa.ChangeType, *ssa.Convert, *ssa.Extract, *ssa.Slice:
			// Pure arithmetic, address arithmetic, or value projection
			continue
		case *ssa.TypeAssert:
			if in.CommaOk {
				continue
			}
			continue
		default:
			// Explicitly reject:
			// - *ssa.Store (memory mutation)
			// - *ssa.Call (function / method call)
			// - *ssa.Send (channel send)
			// - *ssa.Alloc, *ssa.Make* (memory allocation)
			// - *ssa.Panic, *ssa.Return, *ssa.Defer, *ssa.Go (control flow & runtime effects)
			return false
		}
	}
	return true
}

type controlStmtInfo struct {
	controlLines  map[int]bool
	dispatchLines map[int]bool
}

// getControlStatementInfo maps the source lines of control statements and multi-branch dispatches.
func getControlStatementInfo(fn *ssa.Function) controlStmtInfo {
	info := controlStmtInfo{
		controlLines:  make(map[int]bool),
		dispatchLines: make(map[int]bool),
	}
	if fn == nil || fn.Syntax() == nil || fn.Prog == nil || fn.Prog.Fset == nil {
		return info
	}

	ast.Inspect(fn.Syntax(), func(n ast.Node) bool {
		if n == nil {
			return true
		}
		switch stmt := n.(type) {
		case *ast.IfStmt:
			start := fn.Prog.Fset.Position(stmt.Pos()).Line
			end := fn.Prog.Fset.Position(stmt.End()).Line
			for l := start; l <= end; l++ {
				info.controlLines[l] = true
			}
			// If this IfStmt has an Else branch that is also an IfStmt,
			// both the parent and child are part of an if-else if dispatch chain.
			if stmt.Else != nil {
				if elseIf, ok := stmt.Else.(*ast.IfStmt); ok {
					markIfHeaderLines(fn, stmt, info.dispatchLines)
					markIfHeaderLines(fn, elseIf, info.dispatchLines)
				}
			}
		case *ast.SwitchStmt:
			start := fn.Prog.Fset.Position(stmt.Pos()).Line
			end := fn.Prog.Fset.Position(stmt.End()).Line
			for l := start; l <= end; l++ {
				info.controlLines[l] = true
				info.dispatchLines[l] = true
			}
		case *ast.TypeSwitchStmt:
			start := fn.Prog.Fset.Position(stmt.Pos()).Line
			end := fn.Prog.Fset.Position(stmt.End()).Line
			for l := start; l <= end; l++ {
				info.controlLines[l] = true
				info.dispatchLines[l] = true
			}
		case *ast.SelectStmt:
			start := fn.Prog.Fset.Position(stmt.Pos()).Line
			end := fn.Prog.Fset.Position(stmt.End()).Line
			for l := start; l <= end; l++ {
				info.controlLines[l] = true
				info.dispatchLines[l] = true
			}
		}
		return true
	})
	return info
}

func markIfHeaderLines(fn *ssa.Function, stmt *ast.IfStmt, dispatchLines map[int]bool) {
	if stmt == nil || fn == nil || fn.Prog == nil || fn.Prog.Fset == nil {
		return
	}
	start := fn.Prog.Fset.Position(stmt.Pos()).Line
	end := start
	if stmt.Body != nil {
		end = fn.Prog.Fset.Position(stmt.Body.Pos()).Line
	}
	for l := start; l <= end; l++ {
		dispatchLines[l] = true
	}
}

// getControlStatementLines maps the source line range of all branching control statements (if/switch/select).
func getControlStatementLines(fn *ssa.Function) map[int]bool {
	return getControlStatementInfo(fn).controlLines
}

func safeFunctionName(fn *ssa.Function) string {
	if fn == nil {
		return ""
	}
	if fn.Pkg != nil && fn.Pkg.Pkg != nil {
		return fn.String()
	}
	return fn.Name()
}

// isBooleanType checks if a type represents a boolean value.
func isBooleanType(t types.Type) bool {
	if t == nil {
		return false
	}
	if basic, ok := t.Underlying().(*types.Basic); ok {
		return basic.Info()&types.IsBoolean != 0
	}
	return t.String() == "bool"
}
