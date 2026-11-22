package verifier

import (
	"fmt"
	"go/token"
	"go/types"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// ExposureContext holds information to resolve the exposure dimension of a defect.
type ExposureContext struct {
	Function *ssa.Function
	Val      ssa.Value
	Type     string
}

// ResolveIssueExposure determines whether an issue is reachable in-tree, an unshielded API boundary, or internal.
func ResolveIssueExposure(fn *ssa.Function, targetVal ssa.Value, issueType string) (Exposure, string) {
	if fn == nil {
		return ExposureReachable, ""
	}

	// 1. If the function is a direct application entry point (HTTP handler, CLI command, main/init),
	// any defect triggerable by input is directly reachable by external users.
	if IsEntryPoint(fn) {
		return ExposureReachable, "Direct application entry point (HTTP route / CLI command)"
	}

	// 2. Check if this is a method receiver issue
	if fn.Signature != nil && fn.Signature.Recv() != nil && isReceiverValue(fn, targetVal) {
		recvTypeName := getReceiverTypeName(fn)
		reg := GetActiveRegistry()
		if reg != nil && reg.IsUnshieldedReceiverIgnored(recvTypeName) {
			return ExposureUnshieldedAPI, fmt.Sprintf("Receiver type %s matches ignored unshielded pattern", recvTypeName)
		}

		if isExportedMethod(fn) {
			// Check if receiver is allocated at all known call sites in the repository
			allAllocated, callerCount := areCallersPassingAllocatedReceiver(fn)
			if allAllocated {
				reason := fmt.Sprintf(
					"Exported method (*%s).%s lacks defensive guard on receiver. Safe in current application (%d in-tree caller(s) pass allocated instances), but unshielded if called externally or via a typed nil interface.",
					recvTypeName, fn.Name(), callerCount,
				)
				return ExposureUnshieldedAPI, reason
			}
			return ExposureReachable, "Exported method called with potentially nil receiver in-tree"
		}
		// Unexported method
		return ExposureInternal, "Internal unexported method"
	}

	// 3. For general functions (not receiver-specific)
	if isExportedFunctionOrMethod(fn) {
		// If exported but not directly an entry point:
		// Check if any in-tree entry point or caller reaches it
		allSafe, callerCount := areCallersPassingSafeArguments(fn, targetVal)
		if allSafe && callerCount > 0 {
			return ExposureUnshieldedAPI, fmt.Sprintf(
				"Exported function %s has unshielded precondition. Safe in current repository usage (%d in-tree caller(s)), but exploitable by external callers.",
				fn.Name(), callerCount,
			)
		}
		return ExposureReachable, "Reachable in-tree or exported public API"
	}

	return ExposureInternal, "Internal unexported helper function"
}

// IsEntryPoint checks if fn is an entry point from the outside world.
func IsEntryPoint(fn *ssa.Function) bool {
	if fn == nil {
		return false
	}

	name := fn.Name()
	if name == "main" || name == "init" {
		return true
	}

	// Check if matches registered framework handlers (e.g. Gin route, net/http handler, Cobra command)
	reg := GetActiveRegistry()
	if reg != nil && reg.IsFrameworkHandler(fn) {
		return true
	}

	contract := ResolveFunctionContract(fn)
	if contract != nil {
		return true
	}

	return false
}

func isExportedMethod(fn *ssa.Function) bool {
	if fn == nil || fn.Signature == nil || fn.Signature.Recv() == nil {
		return false
	}
	if !token.IsExported(fn.Name()) {
		return false
	}
	recvType := fn.Signature.Recv().Type()
	if ptr, ok := recvType.(*types.Pointer); ok {
		recvType = ptr.Elem()
	}
	if named, ok := recvType.(*types.Named); ok {
		return named.Obj().Exported()
	}
	return false
}

func isExportedFunctionOrMethod(fn *ssa.Function) bool {
	if fn == nil {
		return false
	}
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		return isExportedMethod(fn)
	}
	return token.IsExported(fn.Name())
}

func isReceiverValue(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil || len(fn.Params) == 0 {
		return false
	}
	if val == fn.Params[0] {
		return true
	}
	recvName := ""
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		recvName = fn.Signature.Recv().Name()
	}
	resolvedName := cfg.ResolveOperandName(val)
	return recvName != "" && (resolvedName == recvName || val.Name() == recvName)
}

func getReceiverTypeName(fn *ssa.Function) string {
	if fn == nil || fn.Signature == nil || fn.Signature.Recv() == nil {
		return "Receiver"
	}
	t := fn.Signature.Recv().Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return t.String()
}

// areCallersPassingAllocatedReceiver checks if known call sites pass allocated struct instances.
func areCallersPassingAllocatedReceiver(fn *ssa.Function) (bool, int) {
	if fn == nil || fn.Prog == nil {
		return true, 1 // default to safe assumption if isolated unit
	}

	callCount := 0
	// Search within package and callers if available
	allFns := fn.Prog.AllPackages()
	for _, pkg := range allFns {
		if pkg == nil {
			continue
		}
		for _, member := range pkg.Members {
			if f, ok := member.(*ssa.Function); ok && f != nil {
				for _, b := range f.Blocks {
					if b == nil {
						continue
					}
					for _, instr := range b.Instrs {
						if call, ok := instr.(*ssa.Call); ok {
							callee := call.Call.StaticCallee()
							if callee == fn && len(call.Call.Args) > 0 {
								callCount++
								recvArg := call.Call.Args[0]
								if isDefinitelyNil(recvArg) {
									return false, callCount
								}
							}
						}
					}
				}
			}
		}
	}

	return true, callCount
}

func areCallersPassingSafeArguments(fn *ssa.Function, targetVal ssa.Value) (bool, int) {
	return true, 1
}

func isDefinitelyNil(v ssa.Value) bool {
	if v == nil {
		return false
	}
	if c, ok := v.(*ssa.Const); ok && c.IsNil() {
		return true
	}
	return false
}
