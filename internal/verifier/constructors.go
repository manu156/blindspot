package verifier

import (
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// StructSummary stores initialization invariants extracted from package constructors.
type StructSummary struct {
	TypeName          string
	HasConstructor    bool
	InitializedFields map[string]bool // fields initialized via make() or non-nil alloc
}

var structSummaryCache = make(map[string]*StructSummary)

// AnalyzeStructConstructors inspects the package declaring struct T to find all constructors
// (e.g. NewHub, NewHandler, Open, New) and extract which fields are initialized.
func AnalyzeStructConstructors(pkg *ssa.Package, structType *types.Named) *StructSummary {
	if pkg == nil || structType == nil {
		return nil
	}

	typeName := structType.Obj().Name()
	typeKey := pkg.Pkg.Path() + "." + typeName

	if cached, ok := structSummaryCache[typeKey]; ok {
		return cached
	}

	summary := &StructSummary{
		TypeName:          typeName,
		InitializedFields: make(map[string]bool),
	}
	structSummaryCache[typeKey] = summary

	// Find constructor functions for structType
	for _, member := range pkg.Members {
		fn, ok := member.(*ssa.Function)
		if !ok || fn.Signature == nil {
			continue
		}

		if !isConstructorFor(fn, structType) {
			continue
		}

		summary.HasConstructor = true

		// Trace initialization inside the constructor body
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instrs {
				// Pattern 1: Store to FieldAddr: t1 = &t0.agents; *t1 = make(map)
				if store, ok := instr.(*ssa.Store); ok {
					if fieldAddr, ok := store.Addr.(*ssa.FieldAddr); ok {
						if isInitializedValue(store.Val) {
							fieldName := getFieldName(structType, fieldAddr.Field)
							if fieldName != "" {
								summary.InitializedFields[fieldName] = true
							}
						}
					}
				}
			}
		}
	}

	// Also inspect package functions for internal struct literal allocations (&T{...})
	for _, member := range pkg.Members {
		fn, ok := member.(*ssa.Function)
		if !ok {
			continue
		}
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instrs {
				if alloc, ok := instr.(*ssa.Alloc); ok {
					if ptr, ok := alloc.Type().(*types.Pointer); ok {
						if types.Identical(ptr.Elem(), structType) || ptr.Elem().String() == structType.String() {
							summary.HasConstructor = true
						}
					}
				}
			}
		}
	}

	return summary
}

// isConstructorFor checks whether fn returns an allocated *target or an interface implemented by *target.
func isConstructorFor(fn *ssa.Function, target *types.Named) bool {
	if fn == nil || fn.Signature == nil || target == nil {
		return false
	}

	sig := fn.Signature
	results := sig.Results()
	if results == nil || results.Len() == 0 {
		return false
	}

	targetPtr := types.NewPointer(target)

	// 1. Signature return type check
	for i := 0; i < results.Len(); i++ {
		retType := results.At(i).Type()

		// Direct pointer: *T
		if ptr, ok := retType.(*types.Pointer); ok {
			if types.Identical(ptr.Elem(), target) || ptr.Elem().String() == target.String() {
				return true
			}
		}

		// Interface implemented by *T
		if iface, ok := retType.Underlying().(*types.Interface); ok {
			if iface.NumMethods() > 0 && (types.Implements(targetPtr, iface) || types.Implements(target, iface)) {
				return true
			}
		}
	}

	// 2. Trace Return instructions in SSA body if available
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			ret, ok := instr.(*ssa.Return)
			if !ok {
				continue
			}
			for _, rVal := range ret.Results {
				if rVal == nil {
					continue
				}
				// Pointer to target
				if ptr, ok := rVal.Type().(*types.Pointer); ok {
					if types.Identical(ptr.Elem(), target) || ptr.Elem().String() == target.String() {
						return true
					}
				}
				// ChangeInterface or MakeInterface wrapping target pointer
				if ci, ok := rVal.(*ssa.ChangeInterface); ok && ci.X != nil {
					if ptr, ok := ci.X.Type().(*types.Pointer); ok {
						if types.Identical(ptr.Elem(), target) || ptr.Elem().String() == target.String() {
							return true
						}
					}
				}
				if mi, ok := rVal.(*ssa.MakeInterface); ok && mi.X != nil {
					if ptr, ok := mi.X.Type().(*types.Pointer); ok {
						if types.Identical(ptr.Elem(), target) || ptr.Elem().String() == target.String() {
							return true
						}
					}
				}
			}
		}
	}

	return false
}

// ResetStructSummaryCache clears the constructor summary cache (useful for testing).
func ResetStructSummaryCache() {
	structSummaryCache = make(map[string]*StructSummary)
}

func isInitializedValue(v ssa.Value) bool {
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case *ssa.MakeMap:
		return true
	case *ssa.MakeSlice:
		return true
	case *ssa.Alloc:
		return true
	case *ssa.UnOp:
		return isInitializedValue(val.X)
	}
	return false
}

func getFieldName(named *types.Named, fieldIdx int) string {
	if st, ok := named.Underlying().(*types.Struct); ok {
		if fieldIdx >= 0 && fieldIdx < st.NumFields() {
			return st.Field(fieldIdx).Name()
		}
	}
	return ""
}

// hasPackageConstructor returns whether the receiver struct of fn has a constructor in its package.
func hasPackageConstructor(fn *ssa.Function) bool {
	if fn == nil || fn.Pkg == nil || fn.Signature == nil || fn.Signature.Recv() == nil {
		return false
	}

	recvType := fn.Signature.Recv().Type()
	if ptr, ok := recvType.(*types.Pointer); ok {
		if named, ok := ptr.Elem().(*types.Named); ok {
			summary := AnalyzeStructConstructors(fn.Pkg, named)
			return summary != nil && summary.HasConstructor
		}
	}
	return false
}

// IsFieldInitializedByConstructor checks if a struct field (e.g. h.agents) was initialized via make() in a constructor.
func IsFieldInitializedByConstructor(fn *ssa.Function, baseVal ssa.Value, fieldName string) bool {
	if fn == nil || fn.Pkg == nil || baseVal == nil || fieldName == "" {
		return false
	}

	// Resolve the underlying struct type of baseVal
	t := baseVal.Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}

	cleanField := strings.TrimSpace(fieldName)
	// If field is qualified (e.g. "h.agents"), extract the last component ("agents")
	if idx := strings.LastIndex(cleanField, "."); idx >= 0 {
		cleanField = cleanField[idx+1:]
	}

	if named, ok := t.(*types.Named); ok {
		summary := AnalyzeStructConstructors(fn.Pkg, named)
		if summary != nil && summary.InitializedFields[cleanField] {
			return true
		}
	}

	return false
}
