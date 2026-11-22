package cfg

import (
	"fmt"
	"path/filepath"
	"strings"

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
		Dir:  filepath.Dir(absPath),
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

	prog, _ := ssautil.Packages(pkgs, ssa.InstantiateGenerics)
	prog.Build()

	cleanName := strings.TrimPrefix(funcName, "*")
	if idx := strings.LastIndex(cleanName, "."); idx != -1 {
		cleanName = cleanName[idx+1:]
	}

	allFns := ssautil.AllFunctions(prog)
	for fn := range allFns {
		if fn == nil {
			continue
		}
		if fn.Name() == funcName || fn.Name() == cleanName || fn.String() == funcName || strings.HasSuffix(fn.String(), "."+cleanName) {
			return fn, nil
		}
	}
	return nil, fmt.Errorf("function %q not found in %s", funcName, filePath)
}
