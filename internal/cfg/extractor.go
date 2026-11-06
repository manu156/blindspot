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

	switch v := cond.(type) {
	case *ssa.BinOp:
		c.LHS = resolveOperandName(v.X)
		c.RHS = resolveOperandName(v.Y)
		c.LHSType = resolveTypeName(v.X.Type())
		if negated {
			c.Op = negateOp(v.Op)
			c.Source = fmt.Sprintf("%s %s %s", c.LHS, c.Op, c.RHS)
		} else {
			c.Op = v.Op.String()
			c.Source = fmt.Sprintf("%s %s %s", c.LHS, c.Op, c.RHS)
		}
	case *ssa.UnOp:
		if v.Op == token.NOT {
			c.Op = "!"
			inner := resolveOperandName(v.X)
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
		name := resolveOperandName(cond)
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

// resolveOperandName traces an SSA value back to a meaningful source-level name.
func resolveOperandName(v ssa.Value) string {
	if v == nil {
		return "nil"
	}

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
		base := resolveOperandName(val.X)
		if st, ok := deref(val.X.Type()).Underlying().(*types.Struct); ok {
			if val.Field < st.NumFields() {
				return base + "." + st.Field(val.Field).Name()
			}
		}
		return fmt.Sprintf("%s.field_%d", base, val.Field)
	case *ssa.Field:
		base := resolveOperandName(val.X)
		if st, ok := deref(val.X.Type()).Underlying().(*types.Struct); ok {
			if val.Field < st.NumFields() {
				return base + "." + st.Field(val.Field).Name()
			}
		}
		return fmt.Sprintf("%s.field_%d", base, val.Field)
	case *ssa.UnOp:
		if val.Op == token.MUL { // pointer dereference (*x)
			return resolveOperandName(val.X)
		}
		return val.String()
	case *ssa.ChangeType:
		return resolveOperandName(val.X)
	case *ssa.ChangeInterface:
		return resolveOperandName(val.X)
	case *ssa.MakeInterface:
		return resolveOperandName(val.X)
	case *ssa.Convert:
		return resolveOperandName(val.X)
	case *ssa.IndexAddr:
		return fmt.Sprintf("%s[%s]", resolveOperandName(val.X), resolveOperandName(val.Index))
	case *ssa.Call:
		return formatCall(val)
	case *ssa.Phi:
		// Use the first non-temporary edge name
		for _, edge := range val.Edges {
			name := resolveOperandName(edge)
			if name != "" && !strings.HasPrefix(name, "t") {
				return name
			}
		}
		return val.Name()
	case *ssa.Extract:
		return fmt.Sprintf("%s#%d", resolveOperandName(val.Tuple), val.Index)
	case *ssa.Lookup:
		return fmt.Sprintf("%s[%s]", resolveOperandName(val.X), resolveOperandName(val.Index))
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
