package cfg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// EntryPointCategory classifies functions by architectural purpose.
type EntryPointCategory string

const (
	CategoryRoute     EntryPointCategory = "route"      // HTTP & gRPC API Endpoints
	CategoryCLI       EntryPointCategory = "cli"        // CLI commands and main()
	CategoryPublicAPI EntryPointCategory = "public_api" // Exported library APIs
	CategoryWorker    EntryPointCategory = "worker"     // Background workers, message consumers
	CategoryInternal  EntryPointCategory = "internal"   // Private helper functions
)

// RouteInfo holds HTTP or RPC routing metadata.
type RouteInfo struct {
	Method string `json:"method"` // "GET", "POST", "PUT", "DELETE", "RPC"
	Path   string `json:"path"`   // e.g. "/api/v2/checkout"
	Router string `json:"router"` // "net/http", "gin", "echo", "chi", "grpc"
}

// BlindspotSummary provides defect statistics for an entry point.
type BlindspotSummary struct {
	Total      int              `json:"total"`
	Proven     int              `json:"proven"`
	Potential  int              `json:"potential"`
	Reachable  int              `json:"reachable"`
	Unshielded int              `json:"unshielded"`
	TopIssues  []BlindspotIssue `json:"top_issues,omitempty"`
}

// EntryPoint describes an inspected function and its classification.
type EntryPoint struct {
	ID         string             `json:"id"`
	Name       string             `json:"name"`
	Package    string             `json:"package"`
	File       string             `json:"file"`
	Line       int                `json:"line"`
	Category   EntryPointCategory `json:"category"`
	RouteInfo  *RouteInfo         `json:"route_info,omitempty"`
	Signature  string             `json:"signature"`
	Blindspots *BlindspotSummary  `json:"blindspots,omitempty"`
}

// ProjectStats aggregates discovery and vulnerability metrics.
type ProjectStats struct {
	TotalEntryPoints int `json:"total_entry_points"`
	RoutesCount      int `json:"routes_count"`
	CLICount         int `json:"cli_count"`
	PublicAPICount   int `json:"public_api_count"`
	WorkerCount      int `json:"worker_count"`
	VulnerableCount  int `json:"vulnerable_count"`
}

// ProjectManifest contains all classified entry points in a scanned project.
type ProjectManifest struct {
	Name        string        `json:"name"`
	RootPath    string        `json:"root_path"`
	EntryPoints []EntryPoint  `json:"entry_points"`
	Stats       ProjectStats  `json:"stats"`
}

// LoadProject scans a directory, builds SSA for all project packages, and extracts entry points.
func LoadProject(dir string) (*ProjectManifest, *ssa.Program, map[string]*ssa.Function, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to resolve directory: %w", err)
	}

	// Verify directory exists
	fi, err := os.Stat(absDir)
	if err != nil || !fi.IsDir() {
		// If it's a file, load its directory
		absDir = filepath.Dir(absDir)
	}

	pcfg := &packages.Config{
		Mode: packages.LoadAllSyntax,
		Dir:  absDir,
	}

	pkgs, err := packages.Load(pcfg, "./...")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to load packages: %w", err)
	}
	if len(pkgs) == 0 {
		// Fallback to loading current package "."
		pkgs, err = packages.Load(pcfg, ".")
		if err != nil || len(pkgs) == 0 {
			return nil, nil, nil, fmt.Errorf("no Go packages found in %s", absDir)
		}
	}

	prog, ssaPkgs := ssautil.Packages(pkgs, ssa.InstantiateGenerics)
	prog.Build()

	// Map of package path prefixes belonging to this project
	projectPkgPaths := make(map[string]bool)
	for _, p := range pkgs {
		projectPkgPaths[p.PkgPath] = true
	}

	fnMap := make(map[string]*ssa.Function)
	entryPoints := make([]EntryPoint, 0)
	allFns := ssautil.AllFunctions(prog)

	for fn := range allFns {
		if fn == nil || fn.Pkg == nil {
			continue
		}
		// Only analyze functions belonging to this project
		if !projectPkgPaths[fn.Pkg.Pkg.Path()] {
			continue
		}
		// Skip synthetic init functions, closures, and compiler wrappers (e.g. main$1, defer closures)
		if fn.Name() == "init" || strings.HasPrefix(fn.Name(), "$") || strings.Contains(fn.Name(), "$") {
			continue
		}

		pos := fn.Prog.Fset.Position(fn.Pos())
		if !pos.IsValid() || pos.Filename == "" {
			continue
		}

		category, routeInfo := ClassifyFunction(fn)

		// Exclude purely private helpers from the primary EntryPoint manifest
		// (they remain accessible in fnMap for inlining and direct inspection)
		if category == CategoryInternal {
			fnMap[fn.Name()] = fn
			fnMap[fmt.Sprintf("%s.%s", fn.Pkg.Pkg.Name(), fn.Name())] = fn
			continue
		}

		epID := fmt.Sprintf("%s.%s", fn.Pkg.Pkg.Name(), fn.Name())
		sig := formatFunctionSignature(fn)

		ep := EntryPoint{
			ID:        epID,
			Name:      fn.Name(),
			Package:   fn.Pkg.Pkg.Name(),
			File:      pos.Filename,
			Line:      pos.Line,
			Category:  category,
			RouteInfo: routeInfo,
			Signature: sig,
		}
		entryPoints = append(entryPoints, ep)
		fnMap[fn.Name()] = fn
		fnMap[epID] = fn
		fnMap[pos.Filename+":"+fn.Name()] = fn
	}

	// Calculate stats
	stats := ProjectStats{
		TotalEntryPoints: len(entryPoints),
	}
	for _, ep := range entryPoints {
		switch ep.Category {
		case CategoryRoute:
			stats.RoutesCount++
		case CategoryCLI:
			stats.CLICount++
		case CategoryPublicAPI:
			stats.PublicAPICount++
		case CategoryWorker:
			stats.WorkerCount++
		}
	}

	manifest := &ProjectManifest{
		Name:        filepath.Base(absDir),
		RootPath:    absDir,
		EntryPoints: entryPoints,
		Stats:       stats,
	}

	_ = ssaPkgs
	return manifest, prog, fnMap, nil
}

// ClassifyFunction inspects a function's parameters, receiver, and naming to determine its architectural role.
func ClassifyFunction(fn *ssa.Function) (EntryPointCategory, *RouteInfo) {
	if fn == nil {
		return CategoryInternal, nil
	}

	name := fn.Name()

	// 1. CLI Commands: main() or Cobra Run functions
	if name == "main" && fn.Pkg != nil && fn.Pkg.Pkg.Name() == "main" {
		return CategoryCLI, &RouteInfo{Method: "CLI", Path: "main", Router: "cli"}
	}
	if isCLICommand(fn) {
		cmdName := strings.TrimSuffix(strings.TrimPrefix(name, "Run"), "Cmd")
		return CategoryCLI, &RouteInfo{Method: "CLI", Path: strings.ToLower(cmdName), Router: "cobra"}
	}

	// 2. HTTP / gRPC Routes
	if routeInfo := detectHTTPRoute(fn); routeInfo != nil {
		return CategoryRoute, routeInfo
	}

	// 3. Background Workers / Event Listeners
	if isWorkerFunction(fn) {
		return CategoryWorker, nil
	}

	// 4. Public Exported Library APIs (Capitalized name)
	if len(name) > 0 && unicode.IsUpper(rune(name[0])) {
		return CategoryPublicAPI, nil
	}

	// 5. Unexported internal helper
	return CategoryInternal, nil
}

func detectHTTPRoute(fn *ssa.Function) *RouteInfo {
	sig := fn.Signature
	if sig == nil {
		return nil
	}

	params := sig.Params()
	numParams := params.Len()

	// Standard net/http: func(w http.ResponseWriter, r *http.Request)
	if numParams == 2 {
		p0 := params.At(0).Type().String()
		p1 := params.At(1).Type().String()
		if strings.Contains(p0, "ResponseWriter") && strings.Contains(p1, "Request") {
			method, path := inferMethodAndPath(fn.Name())
			return &RouteInfo{Method: method, Path: path, Router: "net/http"}
		}
	}

	// Gin: func(c *gin.Context)
	if numParams == 1 {
		p0 := params.At(0).Type().String()
		if strings.Contains(p0, "gin.Context") {
			method, path := inferMethodAndPath(fn.Name())
			return &RouteInfo{Method: method, Path: path, Router: "gin"}
		}
		if strings.Contains(p0, "echo.Context") {
			method, path := inferMethodAndPath(fn.Name())
			return &RouteInfo{Method: method, Path: path, Router: "echo"}
		}
		if strings.Contains(p0, "fiber.Ctx") {
			method, path := inferMethodAndPath(fn.Name())
			return &RouteInfo{Method: method, Path: path, Router: "fiber"}
		}
	}

	// gRPC Server: (*Server).Method(ctx context.Context, req *...) (*Resp, error)
	if numParams == 2 && fn.Signature.Recv() != nil {
		p0 := params.At(0).Type().String()
		if strings.Contains(p0, "context.Context") && strings.HasSuffix(fn.Signature.Recv().Type().String(), "Server") {
			return &RouteInfo{
				Method: "gRPC",
				Path:   fmt.Sprintf("%s/%s", fn.Signature.Recv().Type().String(), fn.Name()),
				Router: "grpc",
			}
		}
	}

	return nil
}

func inferMethodAndPath(funcName string) (string, string) {
	upper := strings.ToUpper(funcName)
	method := "POST"
	pathSuffix := funcName

	for _, m := range []string{"GET", "POST", "PUT", "DELETE", "PATCH"} {
		if strings.HasPrefix(upper, m) || strings.Contains(upper, m) {
			method = m
			clean := strings.TrimPrefix(upper, m)
			clean = strings.TrimSuffix(clean, "HANDLER")
			clean = strings.TrimSuffix(clean, "ENDPOINT")
			pathSuffix = strings.ToLower(clean)
			break
		}
	}

	if pathSuffix == "" || pathSuffix == funcName {
		pathSuffix = strings.ToLower(strings.TrimSuffix(funcName, "Handler"))
	}

	return method, "/api/" + pathSuffix
}

func isCLICommand(fn *ssa.Function) bool {
	name := strings.ToLower(fn.Name())
	if strings.Contains(name, "command") || strings.Contains(name, "cmd") {
		return true
	}
	sig := fn.Signature
	if sig != nil && sig.Params() != nil {
		for i := 0; i < sig.Params().Len(); i++ {
			pType := sig.Params().At(i).Type().String()
			if strings.Contains(pType, "cobra.Command") || strings.Contains(pType, "cli.Context") {
				return true
			}
		}
	}
	return false
}

func isWorkerFunction(fn *ssa.Function) bool {
	name := strings.ToLower(fn.Name())
	prefixes := []string{"consume", "handleevent", "processmessage", "reconcile", "worker", "onmessage"}
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func formatFunctionSignature(fn *ssa.Function) string {
	if fn.Signature == nil {
		return "func " + fn.Name() + "()"
	}
	var b strings.Builder
	b.WriteString("func ")
	if fn.Signature.Recv() != nil {
		b.WriteString(fmt.Sprintf("(%s) ", fn.Signature.Recv().Type().String()))
	}
	b.WriteString(fn.Name())
	b.WriteString("(")
	params := fn.Signature.Params()
	for i := 0; i < params.Len(); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(params.At(i).Type().String())
	}
	b.WriteString(")")
	results := fn.Signature.Results()
	if results.Len() == 1 {
		b.WriteString(" " + results.At(0).Type().String())
	} else if results.Len() > 1 {
		b.WriteString(" (")
		for i := 0; i < results.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(results.At(i).Type().String())
		}
		b.WriteString(")")
	}
	return b.String()
}
