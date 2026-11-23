package summary

import (
	"context"
	"fmt"
	"go/types"
	"strings"
	"sync"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/smt"
	"golang.org/x/tools/go/ssa"
)

const (
	// MaxInterprocDepth defines the maximum call chain depth to symbolically evaluate
	// on demand (e.g. Handler -> Service -> Helper). Prevents exponential call-tree explosion.
	MaxInterprocDepth = 2
)

// ArgNullability represents the abstract nullability state of an argument.
type ArgNullability int

const (
	ArgUnknown ArgNullability = iota
	ArgKnownNonNil
	ArgKnownNil
)

// AbstractArgState captures the normalized abstract domain for a function argument.
type AbstractArgState struct {
	Index       int
	Nullability ArgNullability
	KnownLen    int // -1 if unknown
}

// ContextKey uniquely identifies a callee evaluated under a normalized abstract calling context.
type ContextKey struct {
	FunctionID string
	ArgsKey    string
}

// RelationalSummary represents verified relational input-output contracts of a function.
type RelationalSummary struct {
	Function        *ssa.Function
	NonNullIfErrNil map[int]bool // Return index guaranteed non-nil whenever error return is nil
	SliceLens       map[int]int  // Return index with fixed slice length under this context
}

// SummaryCache provides thread-safe memoization of evaluated relational summaries.
type SummaryCache struct {
	mu      sync.RWMutex
	entries map[ContextKey]*RelationalSummary
}

// NewSummaryCache creates an empty summary cache.
func NewSummaryCache() *SummaryCache {
	return &SummaryCache{
		entries: make(map[ContextKey]*RelationalSummary),
	}
}

// Get looks up a cached summary by context key.
func (c *SummaryCache) Get(key ContextKey) (*RelationalSummary, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.entries[key]
	return s, ok
}

// Set stores a summary in the cache.
func (c *SummaryCache) Set(key ContextKey, s *RelationalSummary) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = s
}

// Global default cache
var (
	defaultCache   = NewSummaryCache()
	defaultCacheMu sync.RWMutex
)

// GetDefaultCache returns the global default summary cache.
func GetDefaultCache() *SummaryCache {
	defaultCacheMu.RLock()
	defer defaultCacheMu.RUnlock()
	return defaultCache
}

// ResetDefaultCache clears the global summary cache.
func ResetDefaultCache() {
	defaultCacheMu.Lock()
	defer defaultCacheMu.Unlock()
	defaultCache = NewSummaryCache()
}

// DynamicEvaluator performs context-sensitive on-demand evaluation of callees.
type DynamicEvaluator struct {
	Cache       *SummaryCache
	Registry    *SummaryRegistry
	MaxDepth    int
	prog        *ssa.Program
}

// NewDynamicEvaluator creates a new on-demand evaluator.
func NewDynamicEvaluator(reg *SummaryRegistry, prog *ssa.Program) *DynamicEvaluator {
	return &DynamicEvaluator{
		Cache:    GetDefaultCache(),
		Registry: reg,
		MaxDepth: MaxInterprocDepth,
		prog:     prog,
	}
}

// EvaluateCall evaluates an SSA call directly, using its resolved callee if known,
// or falling back to signature-based Go idiom contracts if an interface or external function.
func (e *DynamicEvaluator) EvaluateCall(
	ctx context.Context,
	call *ssa.Call,
	callerConditions []cfg.Condition,
) *RelationalSummary {
	if call == nil {
		return nil
	}

	callee := e.ResolveCallCallee(call)
	if callee != nil {
		args := call.Call.Args
		if call.Call.IsInvoke() && call.Call.Value != nil {
			args = append([]ssa.Value{call.Call.Value}, call.Call.Args...)
		}
		if s := e.EvaluateCallee(ctx, callee, args, callerConditions, 0, nil); s != nil {
			return s
		}
	}

	// Signature-based fallback for interfaces and external packages
	if call.Call.Method != nil {
		if sig, ok := call.Call.Method.Type().(*types.Signature); ok {
			return e.fallbackSummaryFromSignature(sig)
		}
	}
	if sig := call.Call.Signature(); sig != nil {
		return e.fallbackSummaryFromSignature(sig)
	}

	return nil
}

func (e *DynamicEvaluator) fallbackSummaryFromSignature(sig *types.Signature) *RelationalSummary {
	summary := &RelationalSummary{
		NonNullIfErrNil: make(map[int]bool),
		SliceLens:       make(map[int]int),
	}
	if sig == nil || sig.Results() == nil {
		return summary
	}
	results := sig.Results()
	if results.Len() == 2 {
		ret0 := results.At(0).Type()
		ret1 := results.At(1).Type()
		_, isPtr := ret0.Underlying().(*types.Pointer)
		isErr := strings.Contains(ret1.String(), "error")
		if isPtr && isErr {
			summary.NonNullIfErrNil[0] = true
		}
	}
	return summary
}

// EvaluateCallee evaluates a callee function under the caller's specific argument context.
func (e *DynamicEvaluator) EvaluateCallee(
	ctx context.Context,
	callee *ssa.Function,
	args []ssa.Value,
	callerConditions []cfg.Condition,
	depth int,
	callStack map[*ssa.Function]bool,
) *RelationalSummary {
	if callee == nil {
		return nil
	}

	// 1. Recursion and Depth Safeguards
	if depth >= e.MaxDepth || (callStack != nil && callStack[callee]) {
		return e.fallbackSummary(callee)
	}

	// 2. Compute normalized abstract calling state
	argStates := e.abstractArguments(callee, args, callerConditions)
	key := ContextKey{
		FunctionID: callee.String(),
		ArgsKey:    serializeArgStates(argStates),
	}

	// 3. Cache lookup
	if s, ok := e.Cache.Get(key); ok {
		return s
	}

	// 4. Fallback for external or empty body functions
	if len(callee.Blocks) == 0 {
		summary := e.fallbackSummary(callee)
		e.Cache.Set(key, summary)
		return summary
	}

	// 5. Track active call stack for cycle prevention
	newStack := make(map[*ssa.Function]bool, len(callStack)+1)
	for k, v := range callStack {
		newStack[k] = v
	}
	newStack[callee] = true

	// 6. Harvest callee paths
	paths := cfg.HarvestPaths(callee)
	if len(paths) == 0 {
		summary := e.fallbackSummary(callee)
		e.Cache.Set(key, summary)
		return summary
	}

	// 7. Inject caller preconditions into callee
	preconditions := e.buildCalleePreconditions(callee, argStates)
	var feasiblePaths []cfg.ExecutionPath

	for _, p := range paths {
		combined := append(append([]cfg.Condition{}, preconditions...), p.Conditions...)
		script := smt.TranslateToSMT(combined)
		res, err := smt.CheckSAT(ctx, script)
		if err == nil && res == smt.Unsat {
			continue // Infeasible under caller's preconditions
		}
		feasiblePaths = append(feasiblePaths, p)
	}

	if len(feasiblePaths) == 0 {
		feasiblePaths = paths
	}

	// 8. Analyze feasible returns to extract relational postconditions
	summary := e.extractRelationalPostconditions(callee, feasiblePaths)
	e.Cache.Set(key, summary)
	return summary
}

// ResolveCallCallee attempts to resolve the static or dynamic callee of an SSA call.
func (e *DynamicEvaluator) ResolveCallCallee(call *ssa.Call) *ssa.Function {
	if call == nil {
		return nil
	}
	callee := call.Call.StaticCallee()
	if callee != nil {
		return callee
	}

	// Dynamic method call: t.Method(...)
	if call.Call.Value != nil {
		if fnVal, ok := call.Call.Value.(*ssa.Function); ok {
			return fnVal
		}
	}

	// Interface dispatch lookup via CHA
	if call.Call.Method != nil && len(call.Call.Args) > 0 {
		recvType := call.Call.Args[0].Type()
		prog := e.prog
		if prog == nil && call.Parent() != nil {
			prog = call.Parent().Prog
		}
		if prog != nil {
			mSet := prog.MethodSets.MethodSet(recvType)
			if mSet != nil {
				sel := mSet.Lookup(call.Call.Method.Pkg(), call.Call.Method.Name())
				if sel != nil && sel.Kind() == types.MethodVal {
					return prog.MethodValue(sel)
				}
			}
		}
	}

	return nil
}

func (e *DynamicEvaluator) abstractArguments(fn *ssa.Function, args []ssa.Value, callerConditions []cfg.Condition) []AbstractArgState {
	var states []AbstractArgState
	for idx, arg := range args {
		state := AbstractArgState{
			Index:       idx,
			Nullability: ArgUnknown,
			KnownLen:    -1,
		}

		if arg != nil {
			argName := cfg.ResolveOperandName(arg)
			// Check if caller conditions prove non-null
			if hasNonNullGuard(callerConditions, argName) {
				state.Nullability = ArgKnownNonNil
			} else if isAllocatedValue(arg) {
				state.Nullability = ArgKnownNonNil
			} else if argName == "nil" {
				state.Nullability = ArgKnownNil
			}
		}
		states = append(states, state)
	}
	return states
}

func (e *DynamicEvaluator) buildCalleePreconditions(fn *ssa.Function, argStates []AbstractArgState) []cfg.Condition {
	var conds []cfg.Condition
	offset := 0
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		offset = 1
	}

	for _, state := range argStates {
		paramIdx := state.Index
		if fn.Signature != nil && fn.Signature.Recv() != nil && paramIdx == 0 {
			// Receiver parameter
			if state.Nullability == ArgKnownNonNil {
				conds = append(conds, cfg.Condition{
					LHS:     fn.Params[0].Name(),
					LHSType: "pointer",
					Op:      "!=",
					RHS:     "nil",
					Source:  fmt.Sprintf("%s != nil", fn.Params[0].Name()),
				})
			}
			continue
		}

		actualParamIdx := paramIdx + offset
		if actualParamIdx >= len(fn.Params) {
			continue
		}
		p := fn.Params[actualParamIdx]
		if state.Nullability == ArgKnownNonNil {
			conds = append(conds, cfg.Condition{
				LHS:     p.Name(),
				LHSType: "pointer",
				Op:      "!=",
				RHS:     "nil",
				Source:  fmt.Sprintf("%s != nil", p.Name()),
			})
		}
	}
	return conds
}

func (e *DynamicEvaluator) extractRelationalPostconditions(fn *ssa.Function, paths []cfg.ExecutionPath) *RelationalSummary {
	summary := &RelationalSummary{
		Function:        fn,
		NonNullIfErrNil: make(map[int]bool),
		SliceLens:       make(map[int]int),
	}

	// Determine error return index if any
	errIdx := -1
	if fn.Signature != nil && fn.Signature.Results() != nil {
		res := fn.Signature.Results()
		for i := 0; i < res.Len(); i++ {
			if strings.Contains(res.At(i).Type().String(), "error") {
				errIdx = i
				break
			}
		}
	}

	// Track return properties across all return blocks
	returnCount := 0
	nonNullWhenErrNilCount := make(map[int]int)
	errNilPathCount := 0

	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			ret, ok := instr.(*ssa.Return)
			if !ok {
				continue
			}
			returnCount++

			isErrNil := false
			if errIdx != -1 && errIdx < len(ret.Results) {
				errVal := ret.Results[errIdx]
				if isNilConstant(errVal) {
					isErrNil = true
				}
			} else if errIdx == -1 {
				isErrNil = true
			}

			if isErrNil {
				errNilPathCount++
				for rIdx, rVal := range ret.Results {
					if rIdx == errIdx {
						continue
					}
					if isGuaranteedNonNullReturn(rVal) {
						nonNullWhenErrNilCount[rIdx]++
					}
				}
			}
		}
	}

	// If in all return paths where error is nil, result is non-nil:
	if errNilPathCount > 0 {
		for rIdx, count := range nonNullWhenErrNilCount {
			if count == errNilPathCount {
				summary.NonNullIfErrNil[rIdx] = true
			}
		}
	}

	// If no explicit returns were found (or it's external), apply standard Go idiom fallback
	if len(summary.NonNullIfErrNil) == 0 {
		summary = e.fallbackSummary(fn)
	}

	return summary
}

func (e *DynamicEvaluator) fallbackSummary(fn *ssa.Function) *RelationalSummary {
	summary := &RelationalSummary{
		Function:        fn,
		NonNullIfErrNil: make(map[int]bool),
		SliceLens:       make(map[int]int),
	}

	// Standard Go idiom: func(...) (*T, ..., error) -> ret[0] != nil when err == nil
	if fn != nil && fn.Signature != nil && fn.Signature.Results() != nil {
		results := fn.Signature.Results()
		if results.Len() >= 2 {
			ret0 := results.At(0).Type()
			retLast := results.At(results.Len() - 1).Type()
			_, isPtr := ret0.Underlying().(*types.Pointer)
			isErr := strings.Contains(retLast.String(), "error")
			if isPtr && isErr {
				summary.NonNullIfErrNil[0] = true
			}
		} else if results.Len() == 1 {
			ret0 := results.At(0).Type()
			if _, isPtr := ret0.Underlying().(*types.Pointer); isPtr {
				pkgPath := ""
				if fn.Pkg != nil && fn.Pkg.Pkg != nil {
					pkgPath = fn.Pkg.Pkg.Path()
				}
				fnName := fn.Name()
				if isStandardLibraryConstructor(pkgPath, fnName) {
					summary.NonNullIfErrNil[0] = true
				}
			}
		}
	}
	return summary
}

func isStandardLibraryConstructor(pkgPath, fnName string) bool {
	if pkgPath == "os/exec" && (fnName == "Command" || fnName == "CommandContext") {
		return true
	}
	if (pkgPath == "net/http" || pkgPath == "bytes" || pkgPath == "strings") && strings.HasPrefix(fnName, "New") {
		return true
	}
	if pkgPath == "regexp" && strings.HasPrefix(fnName, "Must") {
		return true
	}
	return false
}

func isGuaranteedNonNullReturn(v ssa.Value) bool {
	v = unwrapValue(v)
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case *ssa.Alloc:
		return true // Stack-allocated or composite literal pointer (&T{})
	case *ssa.MakeSlice, *ssa.MakeMap, *ssa.MakeChan:
		return true
	case *ssa.Const:
		return !val.IsNil()
	case *ssa.UnOp:
		if val.Op.String() == "*" {
			if _, ok := val.X.(*ssa.Alloc); ok {
				return true
			}
		}
	}
	return false
}

func isAllocatedValue(v ssa.Value) bool {
	v = unwrapValue(v)
	if v == nil {
		return false
	}
	_, isAlloc := v.(*ssa.Alloc)
	return isAlloc
}

func isNilConstant(v ssa.Value) bool {
	v = unwrapValue(v)
	if v == nil {
		return false
	}
	if c, ok := v.(*ssa.Const); ok {
		return c.IsNil()
	}
	return false
}

func hasNonNullGuard(conditions []cfg.Condition, varName string) bool {
	clean := strings.TrimPrefix(varName, "*")
	for _, c := range conditions {
		lhsClean := strings.TrimPrefix(c.LHS, "*")
		if lhsClean == clean && c.Op == "!=" && c.RHS == "nil" {
			return true
		}
	}
	return false
}

func serializeArgStates(states []AbstractArgState) string {
	var b strings.Builder
	for _, s := range states {
		b.WriteString(fmt.Sprintf("%d:%d:%d;", s.Index, s.Nullability, s.KnownLen))
	}
	return b.String()
}
