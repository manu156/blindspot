package smt

import (
	"context"
	"fmt"

	"github.com/manu/blindspot/internal/cfg"
)

// PruneStats tracks how many paths were pruned.
type PruneStats struct {
	Total    int `json:"total"`
	Feasible int `json:"feasible"`
	Pruned   int `json:"pruned"`
	Errors   int `json:"errors"`
}

// PrunePaths filters out mathematically infeasible execution paths using Z3.
func PrunePaths(ctx context.Context, paths []cfg.ExecutionPath) ([]cfg.ExecutionPath, PruneStats, error) {
	var feasible []cfg.ExecutionPath
	stats := PruneStats{Total: len(paths)}

	if !Z3Available() {
		// If Z3 is not installed, skip pruning and return all paths
		fmt.Println("⚠ Z3 not found, skipping SMT pruning (all paths assumed feasible)")
		return paths, PruneStats{Total: len(paths), Feasible: len(paths)}, nil
	}

	for _, path := range paths {
		if len(path.Conditions) == 0 {
			feasible = append(feasible, path)
			stats.Feasible++
			continue
		}

		script := TranslateToSMT(path.Conditions)
		result, err := CheckSAT(ctx, script)
		if err != nil {
			// On error, assume feasible (conservative)
			feasible = append(feasible, path)
			stats.Feasible++
			stats.Errors++
			continue
		}

		switch result {
		case Sat, Unknown:
			feasible = append(feasible, path)
			stats.Feasible++
		case Unsat:
			stats.Pruned++
		}
	}

	return feasible, stats, nil
}
