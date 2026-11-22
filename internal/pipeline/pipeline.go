package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
	"github.com/manu/blindspot/internal/llm"
	"github.com/manu/blindspot/internal/smt"
	"github.com/manu/blindspot/internal/summary"
	"github.com/manu/blindspot/internal/verifier"
	"golang.org/x/tools/go/ssa"
)

// Result holds the complete pipeline output.
type Result struct {
	Analysis   *cfg.AnalysisResult  `json:"analysis"`
	PruneStats *smt.PruneStats      `json:"prune_stats,omitempty"`
	Milestones *cfg.MilestoneGraph  `json:"milestones,omitempty"`
	Blindspots []cfg.BlindspotIssue `json:"blindspots,omitempty"`
}

// Options configures the pipeline run.
type Options struct {
	FilePath       string
	FuncName       string
	Model          string
	SkipLLM        bool
	SkipSMT        bool
	ProjectRoot    string
	Mode           string
	ExposureFilter string
}

// Run executes the full analysis pipeline.
func Run(ctx context.Context, opts Options) (*Result, error) {
	result := &Result{}

	// Load project contracts if configured
	projDir := opts.ProjectRoot
	if projDir == "" && opts.FilePath != "" {
		projDir = filepath.Dir(opts.FilePath)
	}
	if reg, err := contracts.LoadProjectContracts(projDir); err == nil && reg != nil {
		verifier.SetActiveRegistry(reg)
	}

	// Phase 1: CFG & Path Harvesting
	fmt.Printf("🔍 Phase 1: Analyzing %s::%s...\n", opts.FilePath, opts.FuncName)

	fn, err := cfg.LoadFunction(opts.FilePath, opts.FuncName)
	if err != nil {
		return nil, fmt.Errorf("phase 1 failed: %w", err)
	}

	if fn != nil && fn.Prog != nil {
		fmt.Println("   📊 Computing inter-procedural summary graph (CHA)...")
		sumReg := summary.BuildProjectSummaries(fn.Prog)
		verifier.SetActiveSummaryRegistry(sumReg)
	}

	paths := cfg.HarvestPaths(fn)
	fmt.Printf("   Found %d execution paths\n", len(paths))

	startLine := 0
	endLine := 0
	if fn != nil && fn.Pos().IsValid() {
		startLine = fn.Prog.Fset.Position(fn.Pos()).Line
	}
	for _, p := range paths {
		if p.LineRange[0] > 0 && (startLine == 0 || p.LineRange[0] < startLine) {
			startLine = p.LineRange[0]
		}
		if p.LineRange[1] > endLine {
			endLine = p.LineRange[1]
		}
	}
	if endLine < startLine {
		endLine = startLine
	}

	analysis := &cfg.AnalysisResult{
		File:          opts.FilePath,
		Function:      opts.FuncName,
		FunctionRange: [2]int{startLine, endLine},
		TotalPaths:    len(paths),
		Paths:         paths,
	}
	result.Analysis = analysis

	// Phase 2: SMT Pruning
	if !opts.SkipSMT {
		fmt.Printf("🧮 Phase 2: SMT pruning via Z3 (%d paths)...\n", len(paths))
		feasible, stats, err := smt.PrunePaths(ctx, paths)
		if err != nil {
			fmt.Printf("   ⚠ SMT pruning error: %v (continuing with all paths)\n", err)
		} else {
			analysis.Paths = feasible
			analysis.TotalPaths = len(feasible)
			result.PruneStats = &stats
			fmt.Printf("   %d/%d paths feasible (%d pruned)\n", stats.Feasible, stats.Total, stats.Pruned)
		}
	}

	// Build the deterministic Control Flow Graph directly from Go SSA + feasible paths
	cfgGraph := cfg.BuildCFGGraph(fn, analysis.Paths)
	result.Milestones = cfgGraph
	fmt.Printf("   Generated deterministic CFG tree with %d nodes and %d edges\n", len(cfgGraph.Milestones), len(cfgGraph.Edges))

	// Phase 2.5: Formal Blindspot Verification (SMT Proofs + Defect Detection)
	fmt.Println("🛡️ Phase 2.5: Formal Blindspot verification (8 checkers)...")
	vResult := verifier.VerifyFunction(ctx, fn, analysis.Paths)
	fmt.Printf("   Discovered %d blindspots (%d formally proven, %d potential | %d reachable, %d unshielded API)\n",
		vResult.Total, vResult.Proven, vResult.Potential, vResult.Reachable, vResult.UnshieldedAPI)

	for _, issue := range vResult.Issues {
		icon := "🚨"
		if issue.Exposure == verifier.ExposureUnshieldedAPI {
			icon = "⚠️ "
		} else if issue.Confidence == verifier.ConfidencePotential {
			icon = "ℹ️ "
		}
		fmt.Printf("   %s [%s][%s][%s] L%d: %s\n",
			icon, issue.Category, issue.Severity, issue.Exposure, issue.Line, issue.Title)
	}

	var cfgIssues []cfg.BlindspotIssue
	reg := verifier.GetActiveRegistry()
	for _, issue := range vResult.Issues {
		if opts.ExposureFilter != "" && opts.ExposureFilter != "all" {
			if string(issue.Exposure) != opts.ExposureFilter && !(opts.ExposureFilter == "unshielded" && issue.Exposure == verifier.ExposureUnshieldedAPI) {
				continue
			}
		}
		if issue.Exposure == verifier.ExposureUnshieldedAPI && reg != nil && !reg.ShouldReportUnshieldedAPI() {
			continue
		}
		cfgIssues = append(cfgIssues, issue.ToCFG())
	}
	result.Blindspots = cfgIssues

	// Inject blindspot ghost nodes and attachments into the graph
	cfg.InjectBlindspots(cfgGraph, cfgIssues)

	// Phase 3: Optional LLM Semantic Clustering (if not disabled)
	if !opts.SkipLLM {
		fmt.Println("🤖 Phase 3: LLM semantic clustering...")

		projectRoot := opts.ProjectRoot
		if projectRoot == "" {
			projectRoot, _ = os.Getwd()
		}

		client, err := llm.NewClient(projectRoot)
		if err != nil {
			fmt.Printf("   ⚠ LLM client error: %v (using deterministic CFG graph)\n", err)
		} else {
			if opts.Model != "" {
				client.SetModel(opts.Model)
			}
			graph, err := llm.ClusterPaths(ctx, client, opts.FuncName, analysis.Paths)
			if err != nil {
				fmt.Printf("   ⚠ LLM clustering error: %v (using deterministic CFG graph)\n", err)
			} else {
				result.Milestones = graph
				fmt.Printf("   Clustered into %d milestones\n", len(graph.Milestones))
			}
		}
	} else {
		fmt.Println("⚡ LLM disabled: serving 100% deterministic compiler CFG tree")
	}

	return result, nil
}

// ProjectOptions configures a multi-package or project-wide scan.
type ProjectOptions struct {
	Dir            string
	Model          string
	SkipLLM        bool
	SkipSMT        bool
	ProjectRoot    string
	CategoryFilter string
	ExposureFilter string
	Mode           string
}

// ProjectResult holds the complete project scan and entry point analyses.
type ProjectResult struct {
	Manifest *cfg.ProjectManifest `json:"manifest"`
	Analyses map[string]*Result   `json:"analyses"`
}

// RunFunction executes the analysis pipeline on an already-resolved SSA function.
func RunFunction(ctx context.Context, fn *ssa.Function, opts Options) (*Result, error) {
	result := &Result{}
	paths := cfg.HarvestPaths(fn)

	pos := fn.Prog.Fset.Position(fn.Pos())
	startLine := 0
	endLine := 0
	if pos.IsValid() {
		startLine = pos.Line
	}
	for _, p := range paths {
		if p.LineRange[0] > 0 && (startLine == 0 || p.LineRange[0] < startLine) {
			startLine = p.LineRange[0]
		}
		if p.LineRange[1] > endLine {
			endLine = p.LineRange[1]
		}
	}
	if endLine < startLine {
		endLine = startLine
	}

	analysis := &cfg.AnalysisResult{
		File:          pos.Filename,
		Function:      fn.Name(),
		FunctionRange: [2]int{startLine, endLine},
		TotalPaths:    len(paths),
		Paths:         paths,
	}
	result.Analysis = analysis

	if !opts.SkipSMT {
		feasible, stats, err := smt.PrunePaths(ctx, paths)
		if err == nil {
			analysis.Paths = feasible
			analysis.TotalPaths = len(feasible)
			result.PruneStats = &stats
		}
	}

	cfgGraph := cfg.BuildCFGGraph(fn, analysis.Paths)
	result.Milestones = cfgGraph

	vResult := verifier.VerifyFunction(ctx, fn, analysis.Paths)
	cfgIssues := make([]cfg.BlindspotIssue, 0)
	reg := verifier.GetActiveRegistry()
	for _, issue := range vResult.Issues {
		if opts.ExposureFilter != "" && opts.ExposureFilter != "all" {
			if string(issue.Exposure) != opts.ExposureFilter && !(opts.ExposureFilter == "unshielded" && issue.Exposure == verifier.ExposureUnshieldedAPI) {
				continue
			}
		}
		if issue.Exposure == verifier.ExposureUnshieldedAPI && reg != nil && !reg.ShouldReportUnshieldedAPI() {
			continue
		}
		cfgIssues = append(cfgIssues, issue.ToCFG())
	}
	result.Blindspots = cfgIssues

	cfg.InjectBlindspots(cfgGraph, cfgIssues)
	return result, nil
}

// RunProject scans a project directory, classifies all entry points, and verifies them.
func RunProject(ctx context.Context, opts ProjectOptions) (*ProjectResult, error) {
	startTime := time.Now()

	fmt.Printf("📂 Loading project configuration from %s...\n", opts.Dir)
	if reg, err := contracts.LoadProjectContracts(opts.Dir); err == nil && reg != nil {
		verifier.SetActiveRegistry(reg)
	}

	fmt.Printf("📦 Loading Go packages and building SSA representation...\n")
	manifest, prog, fnMap, err := cfg.LoadProject(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to load project: %w", err)
	}

	if prog != nil {
		fmt.Printf("📊 Building inter-procedural summary graph (CHA)...\n")
		sumReg := summary.BuildProjectSummaries(prog)
		verifier.SetActiveSummaryRegistry(sumReg)
	}

	res := &ProjectResult{
		Manifest: manifest,
		Analyses: make(map[string]*Result),
	}

	var targetEPs []*cfg.EntryPoint
	for i := range manifest.EntryPoints {
		ep := &manifest.EntryPoints[i]
		if opts.CategoryFilter != "" && opts.CategoryFilter != "all" {
			if !matchesCategoryFilter(string(ep.Category), opts.CategoryFilter) {
				continue
			}
		}
		targetEPs = append(targetEPs, ep)
	}

	totalEPs := len(targetEPs)
	fmt.Printf("🔍 Discovered %d entry points in %s (%d selected for verification):\n",
		len(manifest.EntryPoints), manifest.Name, totalEPs)
	fmt.Printf("   🌐 Routes: %d  |  🚀 CLI: %d  |  📦 Public APIs: %d  |  ⚡ Workers: %d\n",
		manifest.Stats.RoutesCount, manifest.Stats.CLICount, manifest.Stats.PublicAPICount, manifest.Stats.WorkerCount)
	fmt.Println("🛡️ Running formal verification across entry points...")

	unshieldedTotal := 0
	vulnTotal := 0

	for idx, ep := range targetEPs {
		pct := float64(idx+1) / float64(totalEPs) * 100.0

		fn := fnMap[ep.ID]
		if fn == nil {
			fn = fnMap[ep.Name]
		}
		if fn == nil {
			fmt.Printf("   ⚠ [%d/%d] (%.1f%%) [%s] %s: function body not found, skipping\n",
				idx+1, totalEPs, pct, ep.Category, ep.Name)
			continue
		}

		funcOpts := Options{
			FilePath:       ep.File,
			FuncName:       ep.Name,
			SkipSMT:        opts.SkipSMT,
			SkipLLM:        true,
			ExposureFilter: opts.ExposureFilter,
			Mode:           opts.Mode,
		}

		fnRes, err := RunFunction(ctx, fn, funcOpts)
		if err != nil {
			fmt.Printf("   ⚠ [%d/%d] (%.1f%%) [%s] %s: analysis error: %v\n",
				idx+1, totalEPs, pct, ep.Category, ep.Name, err)
			continue
		}

		res.Analyses[ep.ID] = fnRes
		res.Analyses[ep.Name] = fnRes

		proven := 0
		potential := 0
		reachable := 0
		unshielded := 0
		for _, b := range fnRes.Blindspots {
			if b.Confidence == cfg.ConfidenceProven {
				proven++
			} else {
				potential++
			}
			if b.Exposure == cfg.ExposureReachable {
				reachable++
			} else if b.Exposure == cfg.ExposureUnshieldedAPI {
				unshielded++
			}
		}

		topIssues := fnRes.Blindspots
		if topIssues == nil {
			topIssues = make([]cfg.BlindspotIssue, 0)
		}
		ep.Blindspots = &cfg.BlindspotSummary{
			Total:      len(fnRes.Blindspots),
			Proven:     proven,
			Potential:  potential,
			Reachable:  reachable,
			Unshielded: unshielded,
			TopIssues:  topIssues,
		}

		if reachable > 0 {
			vulnTotal++
			manifest.Stats.VulnerableCount++
			fmt.Printf("   🚨 [%d/%d] (%.1f%%) [%s] %s -> %d REACHABLE DEFECT(S)!\n",
				idx+1, totalEPs, pct, ep.Category, ep.Name, reachable)
			for _, issue := range fnRes.Blindspots {
				if issue.Exposure == cfg.ExposureReachable {
					fmt.Printf("      ↳ [%s] L%d: %s\n", issue.Type, issue.Line, issue.Title)
				}
			}
		} else if unshielded > 0 {
			unshieldedTotal++
			if totalEPs <= 100 || (idx+1)%10 == 0 {
				fmt.Printf("   ⚠️  [%d/%d] (%.1f%%) [%s] %s -> %d unshielded API notice(s)\n",
					idx+1, totalEPs, pct, ep.Category, ep.Name, unshielded)
			}
		} else {
			// Clean entry point
			if totalEPs <= 50 {
				fmt.Printf("   ✓  [%d/%d] (%.1f%%) [%s] %s (%d paths, verified safe)\n",
					idx+1, totalEPs, pct, ep.Category, ep.Name, len(fnRes.Analysis.Paths))
			} else if (idx+1)%25 == 0 || (idx+1) == totalEPs {
				fmt.Printf("   ⏳ [%d/%d] (%.1f%%) Progress: %d entry points verified (%s elapsed, %d vulnerable so far)...\n",
					idx+1, totalEPs, pct, idx+1, time.Since(startTime).Round(time.Second), vulnTotal)
			}
		}
	}

	duration := time.Since(startTime).Round(time.Millisecond)
	fmt.Println()
	fmt.Println("================================================================================")
	fmt.Printf("✅ Project verification complete in %s\n", duration)
	fmt.Printf("   📊 Total entry points analyzed:        %d\n", totalEPs)
	fmt.Printf("   🚨 Vulnerable entry points (reachable): %d\n", vulnTotal)
	fmt.Printf("   ⚠️  Unshielded API entry points:         %d\n", unshieldedTotal)
	fmt.Println("================================================================================")

	return res, nil
}

func matchesCategoryFilter(actual, filter string) bool {
	actual = strings.ToLower(actual)
	filter = strings.ToLower(filter)
	for _, f := range strings.Split(filter, ",") {
		f = strings.TrimSpace(f)
		if f == "" || f == "all" {
			return true
		}
		if actual == f || (f == "routes" && actual == "route") || (f == "apis" && actual == "public_api") || (f == "cli" && actual == "cli") || (f == "workers" && actual == "worker") {
			return true
		}
	}
	return false
}

// ToJSON serializes the result to indented JSON.
func (r *Result) ToJSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}
