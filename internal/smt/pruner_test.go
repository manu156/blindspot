package smt

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
)

func TestTranslateToSMT(t *testing.T) {
	conditions := []cfg.Condition{
		{
			LHS:     "req.TotalAmount",
			LHSType: "float",
			Op:      ">",
			RHS:     "1000",
		},
		{
			LHS:     "user.Tier",
			LHSType: "string",
			Op:      "==",
			RHS:     `"VIP"`,
		},
		{
			LHS:     "err",
			LHSType: "error",
			Op:      "==",
			RHS:     "nil",
		},
	}

	smtScript := TranslateToSMT(conditions)
	if smtScript == "" {
		t.Fatal("expected non-empty SMT script")
	}

	res, model, err := CheckSATWithModel(context.Background(), smtScript)
	if err != nil {
		t.Fatalf("CheckSATWithModel failed: %v", err)
	}
	if res != Sat {
		t.Fatalf("expected sat, got %s", res)
	}
	if len(model) == 0 {
		t.Logf("Note: model map is empty or unpopulated")
	}
}

func TestPruneContradictoryPath(t *testing.T) {
	// A path with contradictory conditions: TotalAmount > 1000 AND TotalAmount < 500
	contradictoryPath := cfg.ExecutionPath{
		ID: "dead_path",
		Conditions: []cfg.Condition{
			{
				LHS:     "req.TotalAmount",
				LHSType: "float",
				Op:      ">",
				RHS:     "1000",
			},
			{
				LHS:     "req.TotalAmount",
				LHSType: "float",
				Op:      "<",
				RHS:     "500",
			},
		},
	}

	feasiblePath := cfg.ExecutionPath{
		ID: "live_path",
		Conditions: []cfg.Condition{
			{
				LHS:     "req.TotalAmount",
				LHSType: "float",
				Op:      ">",
				RHS:     "1000",
			},
			{
				LHS:     "req.TotalAmount",
				LHSType: "float",
				Op:      ">=",
				RHS:     "1500",
			},
		},
	}

	paths := []cfg.ExecutionPath{contradictoryPath, feasiblePath}
	feasible, stats, err := PrunePaths(context.Background(), paths)
	if err != nil {
		t.Fatalf("PrunePaths failed: %v", err)
	}

	if stats.Pruned != 1 {
		t.Fatalf("expected 1 pruned path, got %d", stats.Pruned)
	}
	if stats.Feasible != 1 {
		t.Fatalf("expected 1 feasible path, got %d", stats.Feasible)
	}
	if len(feasible) != 1 || feasible[0].ID != "live_path" {
		t.Fatalf("expected only live_path to survive, got %+v", feasible)
	}
}
