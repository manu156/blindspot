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
		t.Logf("Block %d:", b.Index)
		for _, instr := range b.Instrs {
			t.Logf("  %s (%T)", instr, instr)
			if ret, ok := instr.(*ssa.Return); ok {
				t.Logf("    Return results: %v", ret.Results)
				for _, r := range ret.Results {
					t.Logf("      Result operand %s (%T)", r, r)
				}
			}
		}
	}
}
