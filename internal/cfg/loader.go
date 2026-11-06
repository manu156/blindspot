package cfg

import (
	"fmt"
	"path/filepath"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// LoadFunction loads a Go source file, builds SSA, and returns the named function.
func LoadFunction(filePath, funcName string) (*ssa.Function, error) {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	cfg := &packages.Config{
		Mode: packages.LoadAllSyntax,
	}

	pkgs, err := packages.Load(cfg, "file="+absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load package: %w", err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found for %s", filePath)
	}
	if packages.PrintErrors(pkgs) > 0 {
		return nil, fmt.Errorf("package has compilation errors")
	}

	prog, ssaPkgs := ssautil.Packages(pkgs, ssa.InstantiateGenerics)
	prog.Build()

	for _, pkg := range ssaPkgs {
		if pkg == nil {
			continue
		}
		if fn := pkg.Func(funcName); fn != nil {
			return fn, nil
		}
	}
	return nil, fmt.Errorf("function %q not found in %s", funcName, filePath)
}
