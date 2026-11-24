package contracts

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// DetectedDI contains packages and types discovered from DI frameworks.
type DetectedDI struct {
	Framework string   // "wire", "fx", etc.
	Packages  []string // Injected package import paths
	Types     []string // Injected struct/pointer types
}

// DetectProjectDI scans projectRoot for dependency injection configurations
// (such as Google Wire or Uber Fx) and extracts injected packages and types.
func DetectProjectDI(projectRoot string) *DetectedDI {
	if projectRoot == "" {
		return nil
	}

	result := &DetectedDI{
		Packages: make([]string, 0),
		Types:    make([]string, 0),
	}
	pkgSet := make(map[string]bool)
	typeSet := make(map[string]bool)

	// Scan project files looking for Wire or Fx artifacts
	_ = filepath.Walk(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		// Skip vendor and hidden directories (.git, .gemini, etc.)
		if info.IsDir() {
			base := info.Name()
			if strings.HasPrefix(base, ".") || base == "vendor" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}

		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		// 1. Check for Wire generated file: wire_gen.go
		if strings.HasSuffix(path, "wire_gen.go") {
			result.Framework = "wire"
			extractWireGen(path, pkgSet, typeSet)
		} else if strings.HasSuffix(path, "wire.go") {
			if result.Framework == "" {
				result.Framework = "wire"
			}
			extractWireDeclarations(path, pkgSet)
		} else {
			// Check for Uber Fx usage
			extractUberFx(path, pkgSet)
		}

		return nil
	})

	for pkg := range pkgSet {
		result.Packages = append(result.Packages, pkg)
	}
	for typ := range typeSet {
		result.Types = append(result.Types, typ)
	}

	if len(result.Packages) == 0 && len(result.Types) == 0 {
		return nil
	}

	return result
}

// extractWireGen inspects wire_gen.go for constructor calls in injector functions.
func extractWireGen(path string, pkgSet map[string]bool, typeSet map[string]bool) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil || node == nil {
		return
	}

	// Build map from alias/package name to import path
	importMap := make(map[string]string)
	for _, imp := range node.Imports {
		if imp == nil || imp.Path == nil {
			continue
		}
		importPath := strings.Trim(imp.Path.Value, `"`)
		var pkgName string
		if imp.Name != nil && imp.Name.Name != "" {
			pkgName = imp.Name.Name
		} else {
			parts := strings.Split(importPath, "/")
			pkgName = parts[len(parts)-1]
		}
		importMap[pkgName] = importPath
	}

	// Walk function declarations
	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}

		// In wire_gen.go, injectors instantiate services via constructor calls
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			// Look for calls of form pkg.NewXYZ(...)
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if ident, ok := sel.X.(*ast.Ident); ok {
					if fullPkg, exists := importMap[ident.Name]; exists {
						// Only treat internal/project packages as injected receivers
						if !isStandardLibraryPackage(fullPkg) {
							pkgSet[fullPkg] = true
						}
					}
				}
			}
			return true
		})
	}
}

// extractWireDeclarations inspects wire.go for provider sets or wire.Build.
func extractWireDeclarations(path string, pkgSet map[string]bool) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil || node == nil {
		return
	}

	importMap := make(map[string]string)
	for _, imp := range node.Imports {
		if imp == nil || imp.Path == nil {
			continue
		}
		importPath := strings.Trim(imp.Path.Value, `"`)
		var pkgName string
		if imp.Name != nil && imp.Name.Name != "" {
			pkgName = imp.Name.Name
		} else {
			parts := strings.Split(importPath, "/")
			pkgName = parts[len(parts)-1]
		}
		importMap[pkgName] = importPath
	}

	// Walk calls to wire.Build or wire.NewSet
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "Build" || sel.Sel.Name == "NewSet" {
			for _, arg := range call.Args {
				if argSel, ok := arg.(*ast.SelectorExpr); ok {
					if ident, ok := argSel.X.(*ast.Ident); ok {
						if fullPkg, exists := importMap[ident.Name]; exists && !isStandardLibraryPackage(fullPkg) {
							pkgSet[fullPkg] = true
						}
					}
				}
			}
		}
		return true
	})
}

// extractUberFx inspects source files for fx.Provide calls.
func extractUberFx(path string, pkgSet map[string]bool) {
	// Fast check if file references fx before full AST parse
	content, err := os.ReadFile(path)
	if err != nil || (!strings.Contains(string(content), "fx.Provide") && !strings.Contains(string(content), "go.uber.org/fx")) {
		return
	}

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, content, 0)
	if err != nil || node == nil {
		return
	}

	importMap := make(map[string]string)
	hasFx := false
	for _, imp := range node.Imports {
		if imp == nil || imp.Path == nil {
			continue
		}
		importPath := strings.Trim(imp.Path.Value, `"`)
		if importPath == "go.uber.org/fx" {
			hasFx = true
		}
		var pkgName string
		if imp.Name != nil && imp.Name.Name != "" {
			pkgName = imp.Name.Name
		} else {
			parts := strings.Split(importPath, "/")
			pkgName = parts[len(parts)-1]
		}
		importMap[pkgName] = importPath
	}

	if !hasFx {
		return
	}

	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "Provide" {
			for _, arg := range call.Args {
				if argSel, ok := arg.(*ast.SelectorExpr); ok {
					if ident, ok := argSel.X.(*ast.Ident); ok {
						if fullPkg, exists := importMap[ident.Name]; exists && !isStandardLibraryPackage(fullPkg) {
							pkgSet[fullPkg] = true
						}
					}
				}
			}
		}
		return true
	})
}

func isStandardLibraryPackage(pkg string) bool {
	// Standard library packages don't contain a dot in the first segment (domain)
	firstSlash := strings.Index(pkg, "/")
	if firstSlash == -1 {
		return !strings.Contains(pkg, ".")
	}
	return !strings.Contains(pkg[:firstSlash], ".")
}
