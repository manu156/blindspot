package summary

import (
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/ssa"
)

// FunctionSummary captures verified postconditions of a function for compositional verification.
type FunctionSummary struct {
	Function *ssa.Function
	// SliceLenFromParam maps return index to parameter index whose length it matches.
	// e.g. return[0] has same length as param[2]
	SliceLenFromParam map[int]int
	// ConstantSliceLens maps return index to a statically known fixed length.
	ConstantSliceLens map[int]int
	// NonNullReturns records return indices guaranteed non-nil when error is nil.
	NonNullReturns map[int]bool
	// NonNullIfErrNil records return indices guaranteed non-nil when error is nil.
	NonNullIfErrNil map[int]bool
}

// SummaryRegistry stores summaries for all analyzed functions.
type SummaryRegistry struct {
	summaries map[*ssa.Function]*FunctionSummary
	byName    map[string]*FunctionSummary
	Evaluator *DynamicEvaluator
}

// NewSummaryRegistry creates an empty summary registry.
func NewSummaryRegistry() *SummaryRegistry {
	return &SummaryRegistry{
		summaries: make(map[*ssa.Function]*FunctionSummary),
		byName:    make(map[string]*FunctionSummary),
	}
}

// Get returns the summary for a function.
func (r *SummaryRegistry) Get(fn *ssa.Function) *FunctionSummary {
	if fn == nil {
		return nil
	}
	if s, ok := r.summaries[fn]; ok {
		return s
	}
	if s, ok := r.byName[fn.String()]; ok {
		return s
	}
	if s, ok := r.byName[fn.Name()]; ok {
		return s
	}
	return nil
}

// Add registers a summary.
func (r *SummaryRegistry) Add(s *FunctionSummary) {
	if s == nil || s.Function == nil {
		return
	}
	r.summaries[s.Function] = s
	r.byName[s.Function.String()] = s
	r.byName[s.Function.Name()] = s
	if s.Function.RelString(nil) != "" {
		r.byName[s.Function.RelString(nil)] = s
	}
}

// BuildProjectSummaries computes the call graph of a program and generates summaries
// for all functions in bottom-up (reverse topological) order.
func BuildProjectSummaries(prog *ssa.Program) *SummaryRegistry {
	reg := NewSummaryRegistry()
	if prog == nil {
		return reg
	}

	reg.Evaluator = NewDynamicEvaluator(reg, prog)

	cg := cha.CallGraph(prog)
	order := TopologicalOrder(cg)

	// Process in reverse topological order (leaves first)
	for _, fn := range order {
		if fn == nil || len(fn.Blocks) == 0 {
			continue
		}
		s := ExtractSummary(fn, reg)
		if s != nil {
			reg.Add(s)
		}
	}

	return reg
}

// TopologicalOrder returns all functions in reverse topological order (callees before callers).
func TopologicalOrder(cg *callgraph.Graph) []*ssa.Function {
	if cg == nil {
		return nil
	}

	var order []*ssa.Function
	visited := make(map[*callgraph.Node]bool)

	var dfs func(n *callgraph.Node)
	dfs = func(n *callgraph.Node) {
		if n == nil || visited[n] {
			return
		}
		visited[n] = true

		for _, edge := range n.Out {
			if edge != nil && edge.Callee != nil {
				dfs(edge.Callee)
			}
		}

		if n.Func != nil {
			order = append(order, n.Func)
		}
	}

	for _, node := range cg.Nodes {
		dfs(node)
	}

	return order
}

// ExtractSummary analyzes a function's returns and dataflow to construct its summary.
func ExtractSummary(fn *ssa.Function, reg *SummaryRegistry) *FunctionSummary {
	if fn == nil || len(fn.Blocks) == 0 {
		return nil
	}

	s := &FunctionSummary{
		Function:          fn,
		SliceLenFromParam: make(map[int]int),
		ConstantSliceLens: make(map[int]int),
		NonNullReturns:    make(map[int]bool),
		NonNullIfErrNil:   make(map[int]bool),
	}

	paramOffset := 0
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		paramOffset = 1
	}

	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			ret, ok := instr.(*ssa.Return)
			if !ok {
				continue
			}

			for retIdx, val := range ret.Results {
				// 1. Direct MakeSlice: make([]T, len(param)) or make([]T, const)
				if makeSlice, ok := unwrapValue(val).(*ssa.MakeSlice); ok {
					if constLen, ok := resolveConstantInt(makeSlice.Len); ok {
						s.ConstantSliceLens[retIdx] = constLen
					} else if paramIdx := resolveParamLenSource(fn, makeSlice.Len, paramOffset); paramIdx != -1 {
						s.SliceLenFromParam[retIdx] = paramIdx
					}
				}

				// 2. Direct Slice from Array literal: slice [N]T[:]
				if sliceOp, ok := unwrapValue(val).(*ssa.Slice); ok {
					if constLen, ok := resolveStaticArrayLen(sliceOp.X); ok {
						s.ConstantSliceLens[retIdx] = constLen
					}
				}

				// 3. Forwarded Call: return subCall(...)
				if callOp, ok := unwrapValue(val).(*ssa.Call); ok {
					callee := callOp.Call.StaticCallee()
					if callee == nil && reg != nil {
						// Try interface lookup if known
						callee = resolveInterfaceCallee(callOp)
					}
					if callee != nil && reg != nil {
						subSummary := reg.Get(callee)
						if subSummary != nil {
							// If callee's return length depends on a parameter, map it back through call args
							if calleeParamIdx, ok := subSummary.SliceLenFromParam[0]; ok {
								argIdx := calleeParamIdx
								if callee.Signature != nil && callee.Signature.Recv() != nil {
									argIdx = calleeParamIdx + 1
								}
								if argIdx < len(callOp.Call.Args) {
									argVal := callOp.Call.Args[argIdx]
									if callerParamIdx := resolveParamIndex(fn, argVal, paramOffset); callerParamIdx != -1 {
										s.SliceLenFromParam[retIdx] = callerParamIdx
									} else if constLen, ok := ResolveSliceLiteralLen(argVal); ok {
										s.ConstantSliceLens[retIdx] = constLen
									}
								}
							}
						}
					}
				}

				// 4. Extract from tuple: can, err := ...; return can, err
				if ext, ok := unwrapValue(val).(*ssa.Extract); ok {
					if callOp, ok := unwrapValue(ext.Tuple).(*ssa.Call); ok {
						callee := callOp.Call.StaticCallee()
						if callee == nil && reg != nil {
							callee = resolveInterfaceCallee(callOp)
						}
						if callee != nil && reg != nil {
							subSummary := reg.Get(callee)
							if subSummary != nil {
								if calleeParamIdx, ok := subSummary.SliceLenFromParam[ext.Index]; ok {
									argIdx := calleeParamIdx
									if callee.Signature != nil && callee.Signature.Recv() != nil {
										argIdx = calleeParamIdx + 1
									}
									if argIdx < len(callOp.Call.Args) {
										argVal := callOp.Call.Args[argIdx]
										if callerParamIdx := resolveParamIndex(fn, argVal, paramOffset); callerParamIdx != -1 {
											s.SliceLenFromParam[retIdx] = callerParamIdx
										} else if constLen, ok := ResolveSliceLiteralLen(argVal); ok {
											s.ConstantSliceLens[retIdx] = constLen
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	return s
}

// ResolveSliceLiteralLen checks if val is a slice created from a fixed-size array literal [N]T.
func ResolveSliceLiteralLen(v ssa.Value) (int, bool) {
	v = unwrapValue(v)
	if sliceOp, ok := v.(*ssa.Slice); ok {
		return resolveStaticArrayLen(sliceOp.X)
	}
	return 0, false
}

// ResolveKnownSliceLen traces an SSA value within fn and uses summaries to find its proven slice length.
func (r *SummaryRegistry) ResolveKnownSliceLen(fn *ssa.Function, val ssa.Value) (int, bool) {
	if val == nil {
		return 0, false
	}
	v := unwrapValue(val)

	// 1. Direct slice literal or fixed-size array: []T{...} or [N]T{...}
	if constLen, ok := ResolveSliceLiteralLen(v); ok {
		return constLen, true
	}
	if constLen, ok := resolveStaticArrayLen(v); ok {
		return constLen, true
	}

	// 2. Direct make([]T, const)
	if makeSlice, ok := v.(*ssa.MakeSlice); ok {
		if constLen, ok := resolveConstantInt(makeSlice.Len); ok {
			return constLen, true
		}
	}

	// 3. Extract from call: canList = call(...)#0
	if ext, ok := v.(*ssa.Extract); ok {
		if call, ok := unwrapValue(ext.Tuple).(*ssa.Call); ok {
			return r.resolveCallReturnLen(fn, call, ext.Index)
		}
	}

	// 4. Call returning single slice
	if call, ok := v.(*ssa.Call); ok {
		return r.resolveCallReturnLen(fn, call, 0)
	}

	return 0, false
}

func (r *SummaryRegistry) resolveCallReturnLen(fn *ssa.Function, call *ssa.Call, retIdx int) (int, bool) {
	if r == nil || call == nil {
		return 0, false
	}
	callee := call.Call.StaticCallee()
	if callee == nil {
		callee = resolveInterfaceCallee(call)
	}
	if callee == nil {
		// Try resolving dynamic method call: t.Method()
		if call.Call.Value != nil {
			if fnVal, ok := call.Call.Value.(*ssa.Function); ok {
				callee = fnVal
			}
		}
	}
	if callee == nil {
		return 0, false
	}

	sum := r.Get(callee)
	if sum == nil {
		return 0, false
	}

	if constLen, ok := sum.ConstantSliceLens[retIdx]; ok {
		return constLen, true
	}

	if calleeParamIdx, ok := sum.SliceLenFromParam[retIdx]; ok {
		argIdx := calleeParamIdx
		if callee.Signature != nil && callee.Signature.Recv() != nil {
			argIdx = calleeParamIdx + 1
		}
		if argIdx < len(call.Call.Args) {
			argVal := call.Call.Args[argIdx]
			return r.ResolveKnownSliceLen(fn, argVal)
		}
	}

	return 0, false
}

func resolveStaticArrayLen(v ssa.Value) (int, bool) {
	v = unwrapValue(v)
	t := v.Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if arr, ok := t.Underlying().(*types.Array); ok {
		return int(arr.Len()), true
	}
	return 0, false
}

func resolveParamLenSource(fn *ssa.Function, lenVal ssa.Value, paramOffset int) int {
	lenVal = unwrapValue(lenVal)
	// Check for call to builtin len(arg)
	if call, ok := lenVal.(*ssa.Call); ok {
		if builtin, ok := call.Call.Value.(*ssa.Builtin); ok && builtin.Name() == "len" {
			if len(call.Call.Args) > 0 {
				arg := unwrapValue(call.Call.Args[0])
				return resolveParamIndex(fn, arg, paramOffset)
			}
		}
	}
	return -1
}

func resolveParamIndex(fn *ssa.Function, val ssa.Value, paramOffset int) int {
	val = unwrapValue(val)
	for i, p := range fn.Params {
		if i < paramOffset {
			continue
		}
		if p == val || (p.Name() != "" && val.Name() == p.Name()) {
			return i - paramOffset
		}
	}
	return -1
}

func resolveConstantInt(v ssa.Value) (int, bool) {
	v = unwrapValue(v)
	if c, ok := v.(*ssa.Const); ok && c.Value != nil {
		if c.Value.Kind() == constant.Int {
			val, ok := constant.Int64Val(c.Value)
			if ok {
				return int(val), true
			}
		}
	}
	return 0, false
}

func unwrapValue(v ssa.Value) ssa.Value {
	return unwrapValueWithDepth(v, 0, make(map[ssa.Value]bool))
}

func unwrapValueWithDepth(v ssa.Value, depth int, visited map[ssa.Value]bool) ssa.Value {
	if v == nil || depth > 8 || visited[v] {
		return v
	}
	visited[v] = true
	defer delete(visited, v)

	switch val := v.(type) {
	case *ssa.ChangeType:
		return unwrapValueWithDepth(val.X, depth+1, visited)
	case *ssa.ChangeInterface:
		return unwrapValueWithDepth(val.X, depth+1, visited)
	case *ssa.MakeInterface:
		return unwrapValueWithDepth(val.X, depth+1, visited)
	case *ssa.UnOp:
		if val.Op.String() == "*" {
			if alloc, ok := val.X.(*ssa.Alloc); ok && alloc.Referrers() != nil {
				for _, ref := range *alloc.Referrers() {
					if store, ok := ref.(*ssa.Store); ok && store.Addr == alloc {
						return unwrapValueWithDepth(store.Val, depth+1, visited)
					}
				}
			}
		}
		return val
	default:
		return val
	}
}

func resolveInterfaceCallee(call *ssa.Call) *ssa.Function {
	if call.Call.Method != nil && len(call.Call.Args) > 0 {
		recvType := call.Call.Args[0].Type()
		prog := call.Parent().Prog
		mSet := prog.MethodSets.MethodSet(recvType)
		if mSet != nil {
			sel := mSet.Lookup(call.Call.Method.Pkg(), call.Call.Method.Name())
			if sel != nil && sel.Kind() == types.MethodVal {
				return prog.MethodValue(sel)
			}
		}
	}
	return nil
}
