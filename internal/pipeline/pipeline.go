package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/llm"
	"github.com/manu/blindspot/internal/smt"
	"github.com/manu/blindspot/internal/verifier"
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
	FilePath    string
	FuncName    string
	Model       string
	SkipLLM     bool
	SkipSMT     bool
	ProjectRoot string
}

// Run executes the full analysis pipeline.
func Run(ctx context.Context, opts Options) (*Result, error) {
	result := &Result{}

	// Phase 1: CFG & Path Harvesting
	fmt.Printf("🔍 Phase 1: Analyzing %s::%s...\n", opts.FilePath, opts.FuncName)

	fn, err := cfg.LoadFunction(opts.FilePath, opts.FuncName)
	if err != nil {
		return nil, fmt.Errorf("phase 1 failed: %w", err)
	}

	paths := cfg.HarvestPaths(fn)
	fmt.Printf("   Found %d execution paths\n", len(paths))

	analysis := &cfg.AnalysisResult{
		File:       opts.FilePath,
		Function:   opts.FuncName,
		TotalPaths: len(paths),
		Paths:      paths,
	}
	result.Analysis = analysis

	// Phase 2: SMT Pruning
	if !opts.SkipSMT {
		fmt.Println("🧮 Phase 2: SMT pruning via Z3...")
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
	fmt.Println("🛡️ Phase 2.5: Formal Blindspot verification...")
	vResult := verifier.VerifyFunction(ctx, fn, analysis.Paths)
	fmt.Printf("   Discovered %d blindspots (%d formally proven, %d potential)\n", vResult.Total, vResult.Proven, vResult.Potential)

	var cfgIssues []cfg.BlindspotIssue
	for _, issue := range vResult.Issues {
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

// ToJSON serializes the result to indented JSON.
func (r *Result) ToJSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}
