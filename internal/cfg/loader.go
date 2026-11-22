package cfg

import (
	"fmt"
	"os"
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

	var pkgs []*packages.Package
	modRoot := findModuleRoot(absPath)
	if modRoot != "" && !isInsideTestdata(absPath, modRoot) {
		pcfg := &packages.Config{
			Mode: packages.LoadAllSyntax,
			Dir:  modRoot,
		}
		pkgs, _ = packages.Load(pcfg, "./...")
	}

	if len(pkgs) == 0 {
		cfg := &packages.Config{
			Mode: packages.LoadAllSyntax,
			Dir:  filepath.Dir(absPath),
		}
		var loadErr error
		pkgs, loadErr = packages.Load(cfg, "file="+absPath)
		if loadErr != nil || len(pkgs) == 0 {
			pkgs, loadErr = packages.Load(cfg, ".")
		}
		if loadErr != nil {
			return nil, fmt.Errorf("failed to load package: %w", loadErr)
		}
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
	var candidate *ssa.Function
	for fn := range allFns {
		if fn == nil {
			continue
		}
		if fn.Name() == funcName || fn.Name() == cleanName || fn.String() == funcName || strings.HasSuffix(fn.String(), "."+cleanName) {
			pos := fn.Prog.Fset.Position(fn.Pos())
			if pos.IsValid() && (pos.Filename == absPath || pos.Filename == filePath) && len(fn.Blocks) > 0 {
				return fn, nil
			}
			if len(fn.Blocks) > 0 && candidate == nil {
				candidate = fn
			}
		}
	}
	if candidate != nil {
		return candidate, nil
	}
	return nil, fmt.Errorf("function %q not found in %s", funcName, filePath)
}

func findModuleRoot(path string) string {
	dir := filepath.Dir(path)
	for {
		if fi, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !fi.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir || parent == "" {
			break
		}
		dir = parent
	}
	return ""
}

func isInsideTestdata(path, modRoot string) bool {
	rel, err := filepath.Rel(modRoot, path)
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if p == "testdata" {
			return true
		}
	}
	return false
}

