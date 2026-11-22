package verifier

import (
	"go/types"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
	"github.com/manu/blindspot/internal/summary"
	"golang.org/x/tools/go/ssa"
)

var activeRegistry *contracts.Registry
var activeSummaryRegistry *summary.SummaryRegistry

// GetActiveRegistry returns the configured contract registry, lazily initializing with defaults if unset.
func GetActiveRegistry() *contracts.Registry {
	if activeRegistry == nil {
		activeRegistry, _ = contracts.LoadProjectContracts("")
	}
	return activeRegistry
}

// SetActiveRegistry configures the active contract registry.
func SetActiveRegistry(reg *contracts.Registry) {
	activeRegistry = reg
}

// GetActiveSummaryRegistry returns the active inter-procedural summary registry.
func GetActiveSummaryRegistry() *summary.SummaryRegistry {
	return activeSummaryRegistry
}

// SetActiveSummaryRegistry sets the active inter-procedural summary registry.
func SetActiveSummaryRegistry(reg *summary.SummaryRegistry) {
	activeSummaryRegistry = reg
}

// ContainerRole defines whether a parameter is injected by an external runtime container.
type ContainerRole int

const (
	// RoleUserSupplied indicates a parameter supplied by arbitrary callers, where nil is possible.
	RoleUserSupplied ContainerRole = iota
	// RoleContainerInjected indicates a parameter guaranteed non-nil by the framework/runtime container.
	RoleContainerInjected
)

// FunctionContract specifies the environmental invariants of an entry point.
type FunctionContract struct {
	Name            string
	ParamRoles      []ContainerRole
	NonNullReceiver bool
}

// ResolveFunctionContract analyzes a function's type signature and package bindings
// to determine whether it implements a known runtime container interface (HTTP, RPC, CLI).
func ResolveFunctionContract(fn *ssa.Function) *FunctionContract {
	if fn == nil || fn.Signature == nil {
		return nil
	}

	sig := fn.Signature

	// 1. CLI Entry Point: func main() in package main
	if fn.Name() == "main" && fn.Pkg != nil && fn.Pkg.Pkg.Name() == "main" {
		return &FunctionContract{
			Name:            "CLI:main",
			ParamRoles:      nil,
			NonNullReceiver: false,
		}
	}

	// 2. Cobra CLI Command: func(cmd *cobra.Command, args []string) error
	if isCobraRun(sig) {
		return &FunctionContract{
			Name:            "CLI:cobra",
			ParamRoles:      []ContainerRole{RoleContainerInjected, RoleContainerInjected},
			NonNullReceiver: true,
		}
	}

	params := sig.Params()
	numParams := params.Len()

	// 3. Standard library net/http: func(w http.ResponseWriter, r *http.Request, ...)
	if numParams >= 2 {
		p0 := params.At(0).Type().String()
		p1 := params.At(1).Type().String()
		if (strings.Contains(p0, "http.ResponseWriter") || strings.Contains(p0, "ResponseWriter")) &&
			(strings.Contains(p1, "http.Request") || strings.Contains(p1, "Request")) {
			roles := make([]ContainerRole, numParams)
			roles[0] = RoleContainerInjected
			roles[1] = RoleContainerInjected
			return &FunctionContract{
				Name:            "HTTP:net/http",
				ParamRoles:      roles,
				NonNullReceiver: true,
			}
		}
	}

	// 4. Gin Web Framework: func(c *gin.Context)
	if numParams == 1 {
		p0 := params.At(0).Type().String()
		if strings.Contains(p0, "gin.Context") {
			return &FunctionContract{
				Name:            "HTTP:gin",
				ParamRoles:      []ContainerRole{RoleContainerInjected},
				NonNullReceiver: true,
			}
		}
		if strings.Contains(p0, "echo.Context") {
			return &FunctionContract{
				Name:            "HTTP:echo",
				ParamRoles:      []ContainerRole{RoleContainerInjected},
				NonNullReceiver: true,
			}
		}
		if strings.Contains(p0, "fiber.Ctx") {
			return &FunctionContract{
				Name:            "HTTP:fiber",
				ParamRoles:      []ContainerRole{RoleContainerInjected},
				NonNullReceiver: true,
			}
		}
	}

	// 5. gRPC Service Method: (s *Server) Method(ctx context.Context, req *Req) (*Resp, error)
	if numParams == 2 && sig.Recv() != nil {
		p0 := params.At(0).Type().String()
		if strings.Contains(p0, "context.Context") {
			return &FunctionContract{
				Name:            "RPC:grpc",
				ParamRoles:      []ContainerRole{RoleContainerInjected, RoleContainerInjected},
				NonNullReceiver: true,
			}
		}
	}

	// 6. Generic Context Invariant: Any parameter of type context.Context
	// In idiomatic Go, context.Context is passed as param 0 and guaranteed non-nil by convention.
	if numParams > 0 {
		p0 := params.At(0).Type().String()
		if strings.Contains(p0, "context.Context") {
			roles := make([]ContainerRole, numParams)
			roles[0] = RoleContainerInjected
			return &FunctionContract{
				Name:            "ContextInjected",
				ParamRoles:      roles,
				NonNullReceiver: sig.Recv() != nil,
			}
		}
	}

	return nil
}

// IsContainerInjectedParameter checks whether a given parameter is guaranteed non-nil by the framework.
func IsContainerInjectedParameter(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil {
		return false
	}

	reg := GetActiveRegistry()
	if reg != nil && reg.IsNonNilParameter(fn, val) {
		return true
	}

	contract := ResolveFunctionContract(fn)
	if contract == nil {
		return false
	}

	// In Go SSA fn.Params: if fn has a receiver, fn.Params[0] is the receiver,
	// so method parameter 0 is at fn.Params[1].
	offset := 0
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		offset = 1
	}

	resolvedName := cfg.ResolveOperandName(val)
	for i, param := range fn.Params {
		if param == val || (param.Name() != "" && resolvedName == param.Name()) {
			roleIdx := i - offset
			if roleIdx >= 0 && roleIdx < len(contract.ParamRoles) && contract.ParamRoles[roleIdx] == RoleContainerInjected {
				return true
			}
		}
	}

	return false
}

// IsContractProtectedReceiver returns whether the method receiver is guaranteed non-nil
// by the runtime container binding (e.g. router instance registration).
func IsContractProtectedReceiver(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil || fn.Signature == nil || fn.Signature.Recv() == nil {
		return false
	}

	recvName := ""
	if fn.Signature.Recv() != nil {
		recvName = fn.Signature.Recv().Name()
	}
	if len(fn.Params) > 0 && recvName == "" {
		recvName = fn.Params[0].Name()
	}

	// Check if val represents the receiver
	isRecv := false
	if len(fn.Params) > 0 && val == fn.Params[0] {
		isRecv = true
	}
	resolvedName := cfg.ResolveOperandName(val)
	if recvName != "" && (resolvedName == recvName || val.Name() == recvName) {
		isRecv = true
	}

	if !isRecv {
		return false
	}

	// If the author explicitly wrote a defensive nil check on the receiver inside this method,
	// respect that the author considers this receiver nullable.
	if hasExplicitReceiverNilGuard(fn, val) {
		return false
	}

	reg := GetActiveRegistry()
	if reg != nil && reg.IsNonNilReceiver(fn, val) {
		return true
	}

	// If the function adheres to a framework contract (HTTP handler, RPC method),
	// the receiver is registered on the router as an allocated instance.
	contract := ResolveFunctionContract(fn)
	if contract != nil && contract.NonNullReceiver {
		return true
	}

	// Otherwise, check if the struct has a declared constructor in its package
	return hasPackageConstructor(fn)
}

func isCobraRun(sig *types.Signature) bool {
	params := sig.Params()
	if params.Len() == 2 {
		p0 := params.At(0).Type().String()
		p1 := params.At(1).Type().String()
		if strings.Contains(p0, "cobra.Command") && strings.Contains(p1, "[]string") {
			return true
		}
	}
	return false
}

func hasExplicitReceiverNilGuard(fn *ssa.Function, recvVal ssa.Value) bool {
	if fn == nil || recvVal == nil {
		return false
	}
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			if binOp, ok := instr.(*ssa.BinOp); ok {
				if (binOp.X == recvVal || binOp.Y == recvVal) && (binOp.Op.String() == "==" || binOp.Op.String() == "!=") {
					return true
				}
			}
		}
	}
	return false
}
