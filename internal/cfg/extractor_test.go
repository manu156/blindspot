package cfg

import (
	"testing"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

func TestConstantScopeLookup(t *testing.T) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedDeps | packages.NeedTypes |
			packages.NeedSyntax | packages.NeedTypesInfo,
		Dir: "../../testdata/repos/gjson",
	}

	pkgs, err := packages.Load(cfg, ".")
	if err != nil || len(pkgs) == 0 {
		t.Skipf("gjson not available: %v", err)
	}

	prog, ssaPkgs := ssautil.AllPackages(pkgs, ssa.SanityCheckFunctions)
	prog.Build()

	var ssaPkg *ssa.Package
	for _, p := range ssaPkgs {
		if p != nil && p.Pkg.Name() == "gjson" {
			ssaPkg = p
			break
		}
	}
	if ssaPkg == nil {
		t.Fatal("gjson ssa package not found")
	}

	fn := ssaPkg.Prog.LookupMethod(ssaPkg.Type("Result").Type(), ssaPkg.Pkg, "Array")
	if fn == nil {
		// Look up across all members
		for name, mem := range ssaPkg.Members {
			t.Logf("Member: %s (%T)", name, mem)
		}
		t.Fatal("Array method not found")
	}

	t.Logf("Found function: %s", fn.String())
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if ifInstr, ok := instr.(*ssa.If); ok {
				cond := ExtractCondition(ifInstr, ssaPkg.Prog.Fset, false)
				t.Logf("Extracted Condition Source: %s (LHS: %s, Op: %s, RHS: %s)", cond.Source, cond.LHS, cond.Op, cond.RHS)
				negCond := ExtractCondition(ifInstr, ssaPkg.Prog.Fset, true)
				t.Logf("Extracted Negated Condition Source: %s", negCond.Source)

				if _, ok := ifInstr.Cond.(*ssa.BinOp); ok {
					if cond.Source != "t.Type == Null" {
						t.Errorf("expected 't.Type == Null', got '%s'", cond.Source)
					}
					if negCond.Source != "t.Type != Null" {
						t.Errorf("expected 't.Type != Null', got '%s'", negCond.Source)
					}
					if cond.RHS != "0" {
						t.Errorf("expected SMT RHS to be '0', got '%s'", cond.RHS)
					}
				}
			}
		}
	}
}
