package verifier

import (
	"context"
	"fmt"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/smt"
	"golang.org/x/tools/go/ssa"
)

// checkNilMapUpdates detects map assignments (m[k] = v) where the map may be nil.
func checkNilMapUpdates(ctx context.Context, fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenTargets := make(map[string]bool)

	blockToPaths := make(map[int][]cfg.ExecutionPath)
	for _, p := range paths {
		for _, bID := range p.BlockIDs {
			blockToPaths[bID] = append(blockToPaths[bID], p)
		}
	}

	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		traversingPaths := blockToPaths[block.Index]
		if len(traversingPaths) == 0 {
			continue
		}

		for _, instr := range block.Instrs {
			mapUp, ok := instr.(*ssa.MapUpdate)
			if !ok {
				continue
			}

			// If the map was directly initialized via make(map[...]) in the same or dominator block, it's safe
			if isGuaranteedMakeMap(mapUp.Map) {
				continue
			}

			// If the map is a struct field initialized via make() in a package constructor, it's safe
			if isStructFieldInitializedByConstructor(fn, mapUp.Map) {
				continue
			}

			pos := mapUp.Pos()
			if !pos.IsValid() {
				continue
			}
			line := fn.Prog.Fset.Position(pos).Line

			mapName := cfg.ResolveOperandName(mapUp.Map)
			if mapName == "" || (strings.HasPrefix(mapName, "t") && !strings.Contains(mapName, ".")) {
				continue
			}

			locKey := fmt.Sprintf("%s:%d", mapName, line)
			if seenTargets[locKey] {
				continue
			}

			var vulnerablePaths []string
			var triggeringPayload map[string]any

			for _, path := range traversingPaths {
				if hasNilGuard(path.Conditions, mapUp.Map, mapName) {
					continue
				}

				invariants := findRelationalInvariants(fn, mapUp.Map, path.Conditions)
				smtScript := buildNilCheckSMT(path.Conditions, mapUp.Map, mapName, invariants)
				res, model, err := smt.CheckSATWithModel(ctx, smtScript)
				if err == nil && res == smt.Sat {
					vulnerablePaths = append(vulnerablePaths, path.ID)
					if triggeringPayload == nil {
						triggeringPayload = synthesizeNilMapPayload(model, mapName)
					}
				}
			}

			if len(vulnerablePaths) > 0 {
				seenTargets[locKey] = true
				cleanTarget := strings.TrimPrefix(mapName, "*")
				exposure, exposureReason := ResolveIssueExposure(fn, mapUp.Map, "nil_map_write")
				sev := SeverityCritical
				if exposure == ExposureInternal {
					sev = SeverityWarning
				}

				issues = append(issues, Issue{
					ID:             fmt.Sprintf("blindspot_nil_map_%d", line),
					Category:       CategoryCrash,
					Type:           "nil_map_write",
					Confidence:     ConfidenceProven,
					Severity:       sev,
					Exposure:       exposure,
					ExposureReason: exposureReason,
					Title:          fmt.Sprintf("⚠️ Nil Map Assignment: %s", cleanTarget),
					Description:    fmt.Sprintf("Writing to map '%s' at line %d without checking if '%s == nil' or initializing with make(). Writing to a nil map triggers a fatal runtime panic in Go.", cleanTarget, line, cleanTarget),
					Line:           line,
					Target:         cleanTarget,
					Remediation:    fmt.Sprintf("Initialize map before writing: if %s == nil { %s = make(map[...]) }", cleanTarget, cleanTarget),
					MockPayload:    triggeringPayload,
					PathIDs:        vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func isGuaranteedMakeMap(v ssa.Value) bool {
	if v == nil {
		return false
	}
	if _, ok := v.(*ssa.MakeMap); ok {
		return true
	}
	// Check if this value is an un-reassigned load from an Alloc initialized with MakeMap
	if unOp, ok := v.(*ssa.UnOp); ok {
		return isGuaranteedMakeMap(unOp.X)
	}
	return false
}

func isStructFieldInitializedByConstructor(fn *ssa.Function, mapVal ssa.Value) bool {
	if mapVal == nil {
		return false
	}
	if fieldAddr, ok := mapVal.(*ssa.FieldAddr); ok {
		mapName := cfg.ResolveOperandName(mapVal)
		return IsFieldInitializedByConstructor(fn, fieldAddr.X, mapName)
	}
	if field, ok := mapVal.(*ssa.Field); ok {
		mapName := cfg.ResolveOperandName(mapVal)
		return IsFieldInitializedByConstructor(fn, field.X, mapName)
	}
	if unOp, ok := mapVal.(*ssa.UnOp); ok {
		return isStructFieldInitializedByConstructor(fn, unOp.X)
	}
	return false
}

func synthesizeNilMapPayload(model map[string]string, mapName string) map[string]any {
	payload := make(map[string]any)
	clean := strings.TrimPrefix(mapName, "*")
	payload[clean] = nil
	for k, v := range model {
		if strings.HasSuffix(k, "_is_nil") {
			continue
		}
		cleanKey := strings.ReplaceAll(k, "_", ".")
		payload[cleanKey] = v
	}
	return payload
}
