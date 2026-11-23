package cfg

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// ExtractCondition reads an ssa.If's condition and produces a Condition.
func ExtractCondition(ifInstr *ssa.If, fset *token.FileSet, negated bool) Condition {
	cond := ifInstr.Cond
	c := Condition{
		Raw:     cond.String(),
		Negated: negated,
	}

	pos := ifInstr.Pos()
	if !pos.IsValid() && ifInstr.Cond != nil {
		pos = ifInstr.Cond.Pos()
	}
	if pos.IsValid() {
		c.SourceLine = fset.Position(pos).Line
	}

	var currPkg *types.Package
	if ifInstr.Block() != nil && ifInstr.Block().Parent() != nil && ifInstr.Block().Parent().Pkg != nil {
		currPkg = ifInstr.Block().Parent().Pkg.Pkg
	}

	switch v := cond.(type) {
	case *ssa.BinOp:
		c.LHS = resolveOperandName(v.X)
		c.RHS = resolveOperandName(v.Y)
		c.LHSType = resolveTypeName(v.X.Type())

		lhsDisplay := resolveOperandDisplayName(v.X, v.Y.Type(), currPkg)
		rhsDisplay := resolveOperandDisplayName(v.Y, v.X.Type(), currPkg)

		if negated {
			c.Op = negateOp(v.Op)
			c.Source = fmt.Sprintf("%s %s %s", lhsDisplay, c.Op, rhsDisplay)
		} else {
			c.Op = v.Op.String()
			c.Source = fmt.Sprintf("%s %s %s", lhsDisplay, c.Op, rhsDisplay)
		}
	case *ssa.UnOp:
		if v.Op == token.NOT {
			c.Op = "!"
			inner := resolveOperandDisplayName(v.X, nil, currPkg)
			c.LHS = inner
			c.LHSType = "bool"
			if negated {
				c.RHS = "true"
				c.Source = inner // double negation cancels
			} else {
				c.RHS = "false"
				c.Source = fmt.Sprintf("!%s", inner)
			}
		} else {
			c.Source = cond.String()
		}
	case *ssa.Call:
		c.LHS = formatCall(v)
		c.LHSType = "bool"
		c.Op = "=="
		if negated {
			c.RHS = "false"
			c.Source = fmt.Sprintf("!%s", c.LHS)
		} else {
			c.RHS = "true"
			c.Source = c.LHS
		}
	default:
		name := resolveOperandDisplayName(cond, nil, currPkg)
		c.LHS = name
		c.LHSType = resolveTypeName(cond.Type())
		c.Op = "=="
		if negated {
			c.RHS = "false"
			c.Source = fmt.Sprintf("!(%s)", name)
		} else {
			c.RHS = "true"
			c.Source = name
		}
	}

	return c
}

// resolveOperandDisplayName resolves an SSA value to a human-readable source expression,
// mapping constants of named types back to their identifier declarations in the package types.Scope.
func resolveOperandDisplayName(v ssa.Value, targetType types.Type, currPkg *types.Package) string {
	if v == nil {
		return "nil"
	}

	if c, ok := v.(*ssa.Const); ok {
		if c.IsNil() || c.Value == nil {
			return "nil"
		}

		if constName := lookupScopeConst(c, targetType, currPkg); constName != "" {
			return constName
		}

		if c.Value.Kind() == constant.Float {
			return c.Value.String()
		}
		return c.Value.ExactString()
	}

	return resolveOperandName(v)
}

// lookupScopeConst searches package scopes for a types.Const whose type and value match the SSA constant.
func lookupScopeConst(c *ssa.Const, targetType types.Type, currPkg *types.Package) string {
	if c == nil || c.Value == nil {
		return ""
	}

	// Try c.Type() first, then targetType
	var named *types.Named
	if n, ok := c.Type().(*types.Named); ok {
		named = n
	} else if targetType != nil {
		if n, ok := deref(targetType).(*types.Named); ok {
			named = n
		}
	}

	if named == nil {
		return ""
	}

	pkg := named.Obj().Pkg()
	if pkg == nil {
		return ""
	}

	scope := pkg.Scope()
	for _, name := range scope.Names() {
		if name == "_" {
			continue
		}
		obj := scope.Lookup(name)
		if constObj, ok := obj.(*types.Const); ok {
			if types.Identical(constObj.Type(), named) && constObj.Val() != nil {
				if constant.Compare(constObj.Val(), token.EQL, c.Value) {
					if currPkg != nil && pkg.Path() != currPkg.Path() && pkg.Name() != "" {
						return pkg.Name() + "." + constObj.Name()
					}
					return constObj.Name()
				}
			}
		}
	}

	return ""
}

// negateOp returns the logical negation of a comparison operator.
func negateOp(op token.Token) string {
	switch op {
	case token.EQL:
		return "!="
	case token.NEQ:
		return "=="
	case token.LSS:
		return ">="
	case token.LEQ:
		return ">"
	case token.GTR:
		return "<="
	case token.GEQ:
		return "<"
	default:
		return "!(" + op.String() + ")"
	}
}

// ResolveOperandName traces an SSA value back to a meaningful source-level name.
func ResolveOperandName(v ssa.Value) string {
	return resolveOperandName(v)
}

const maxOperandResolveDepth = 10

// resolveOperandName traces an SSA value back to a meaningful source-level name with cycle protection.
func resolveOperandName(v ssa.Value) string {
	return resolveOperandNameInternal(v, 0, make(map[ssa.Value]bool))
}

func resolveOperandNameInternal(v ssa.Value, depth int, visited map[ssa.Value]bool) string {
	if v == nil {
		return "nil"
	}

	if depth > maxOperandResolveDepth || visited[v] {
		if v.Name() != "" {
			return v.Name()
		}
		return v.String()
	}

	visited[v] = true
	defer delete(visited, v)

	switch val := v.(type) {
	case *ssa.Parameter:
		return val.Name()
	case *ssa.Alloc:
		if val.Comment != "" {
			return val.Comment
		}
		return val.Name()
	case *ssa.Const:
		if val.IsNil() || val.Value == nil {
			return "nil"
		}
		if val.Value.Kind() == constant.Float {
			return val.Value.String()
		}
		return val.Value.ExactString()
	case *ssa.FieldAddr:
		base := resolveOperandNameInternal(val.X, depth+1, visited)
		if st, ok := deref(val.X.Type()).Underlying().(*types.Struct); ok {
			if val.Field < st.NumFields() {
				return base + "." + st.Field(val.Field).Name()
			}
		}
		return fmt.Sprintf("%s.field_%d", base, val.Field)
	case *ssa.Field:
		base := resolveOperandNameInternal(val.X, depth+1, visited)
		if st, ok := deref(val.X.Type()).Underlying().(*types.Struct); ok {
			if val.Field < st.NumFields() {
				return base + "." + st.Field(val.Field).Name()
			}
		}
		return fmt.Sprintf("%s.field_%d", base, val.Field)
	case *ssa.Slice:
		if alloc, ok := val.X.(*ssa.Alloc); ok {
			if pt, ok := alloc.Type().(*types.Pointer); ok {
				if arr, ok := pt.Elem().(*types.Array); ok {
					elemName := simplifyTypeName(arr.Elem().String())
					if arr.Len() == 0 {
						return fmt.Sprintf("[]%s{}", elemName)
					}
					return fmt.Sprintf("[]%s{...}", elemName)
				}
			}
		}
		return val.Name()
	case *ssa.MakeSlice:
		if sl, ok := val.Type().Underlying().(*types.Slice); ok {
			elemName := simplifyTypeName(sl.Elem().String())
			return fmt.Sprintf("make([]%s, ...)", elemName)
		}
		return val.Name()
	case *ssa.UnOp:
		if val.Op == token.MUL { // pointer dereference (*x)
			return resolveOperandNameInternal(val.X, depth+1, visited)
		}
		return val.String()
	case *ssa.ChangeType:
		return resolveOperandNameInternal(val.X, depth+1, visited)
	case *ssa.ChangeInterface:
		return resolveOperandNameInternal(val.X, depth+1, visited)
	case *ssa.MakeInterface:
		return resolveOperandNameInternal(val.X, depth+1, visited)
	case *ssa.Convert:
		return resolveOperandNameInternal(val.X, depth+1, visited)
	case *ssa.IndexAddr:
		return fmt.Sprintf("%s[%s]", resolveOperandNameInternal(val.X, depth+1, visited), resolveOperandNameInternal(val.Index, depth+1, visited))
	case *ssa.Call:
		return formatCall(val)
	case *ssa.Phi:
		if val.Comment != "" {
			return val.Comment
		}
		// Use the first non-temporary edge name
		for _, edge := range val.Edges {
			name := resolveOperandNameInternal(edge, depth+1, visited)
			if name != "" && !strings.HasPrefix(name, "t") {
				return name
			}
		}
		return val.Name()
	case *ssa.Extract:
		return fmt.Sprintf("%s#%d", resolveOperandNameInternal(val.Tuple, depth+1, visited), val.Index)
	case *ssa.Lookup:
		return fmt.Sprintf("%s[%s]", resolveOperandNameInternal(val.X, depth+1, visited), resolveOperandNameInternal(val.Index, depth+1, visited))
	default:
		// For SSA temporaries, return the name
		if v.Name() != "" {
			return v.Name()
		}
		return v.String()
	}
}

// deref returns the element type if t is a pointer, otherwise t itself.
func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// simplifyTypeName strips package path from a type name (e.g. "github.com/tidwall/gjson.Result" -> "Result").
func simplifyTypeName(tName string) string {
	if idx := strings.LastIndex(tName, "."); idx != -1 {
		return tName[idx+1:]
	}
	return tName
}

// resolveTypeName returns a simplified type name for SMT translation.
func resolveTypeName(t types.Type) string {
	underlying := t.Underlying()
	switch u := underlying.(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsInteger != 0:
			return "int"
		case u.Info()&types.IsFloat != 0:
			return "float"
		case u.Info()&types.IsString != 0:
			return "string"
		case u.Info()&types.IsBoolean != 0:
			return "bool"
		}
	case *types.Interface:
		if u.NumMethods() > 0 {
			// Check for error interface
			for i := 0; i < u.NumMethods(); i++ {
				if u.Method(i).Name() == "Error" {
					return "error"
				}
			}
		}
		return "interface"
	case *types.Pointer:
		return "pointer"
	}
	return t.String()
}

// formatCall formats an SSA call instruction as a readable string.
func formatCall(call *ssa.Call) string {
	fn := call.Call.StaticCallee()
	if fn != nil {
		return fmt.Sprintf("%s(...)", fn.Name())
	}
	return call.String()
}
