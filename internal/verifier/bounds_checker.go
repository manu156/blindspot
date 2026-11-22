package verifier

import (
	"context"
	"fmt"
	"go/constant"
	"go/types"
	"strconv"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/smt"
	"golang.org/x/tools/go/ssa"
)

// checkBoundsOutOfRange detects slice and array indexing operations that lack length checks.
func checkBoundsOutOfRange(ctx context.Context, fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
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
			targetArr, targetIdx, line, arrVal := extractIndexAccess(fn, instr)
			if targetArr == "" || targetIdx == "" || line == 0 {
				continue
			}

			// Inter-procedural summary check:
			sumReg := GetActiveSummaryRegistry()
			if sumReg != nil && arrVal != nil {
				if knownLen, ok := sumReg.ResolveKnownSliceLen(fn, arrVal); ok {
					if idxInt, err := strconv.Atoi(targetIdx); err == nil {
						if idxInt >= 0 && idxInt < knownLen {
							// Formally proven safe by inter-procedural summary!
							continue
						}
					}
				}
			}

			targetKey := fmt.Sprintf("%s[%s]:%d", targetArr, targetIdx, line)
			if seenTargets[targetKey] {
				continue
			}

			var vulnerablePaths []string
			var triggeringPayload map[string]any

			for _, path := range traversingPaths {
				if hasLengthGuard(path.Conditions, targetArr, targetIdx) {
					continue
				}

				// Formulate SMT check: path.Conditions AND (len(targetArr) <= targetIdx)
				smtScript := buildBoundsCheckSMT(path.Conditions, targetArr, targetIdx)
				res, model, err := smt.CheckSATWithModel(ctx, smtScript)
				if err == nil && res == smt.Sat {
					vulnerablePaths = append(vulnerablePaths, path.ID)
					if triggeringPayload == nil {
						triggeringPayload = synthesizeBoundsPayload(model, targetArr, targetIdx)
					}
				}
			}

			if len(vulnerablePaths) > 0 {
				seenTargets[targetKey] = true
				exposure, exposureReason := ResolveIssueExposure(fn, arrVal, "bounds_out_of_range")
				sev := SeverityCritical
				if exposure == ExposureInternal {
					sev = SeverityWarning
				}

				issues = append(issues, Issue{
					ID:             fmt.Sprintf("blindspot_bounds_%d", line),
					Category:       CategoryCrash,
					Type:           "bounds_out_of_range",
					Confidence:     ConfidenceProven,
					Severity:       sev,
					Exposure:       exposure,
					ExposureReason: exposureReason,
					Title:          fmt.Sprintf("⚠️ Slice Index Out of Bounds: %s[%s]", targetArr, targetIdx),
					Description:    fmt.Sprintf("Accessing '%s[%s]' at line %d has no length guard. Z3 formally proved an input exists where len(%s) <= %s, causing a runtime index out of range panic.", targetArr, targetIdx, line, targetArr, targetIdx),
					Line:           line,
					Target:         fmt.Sprintf("%s[%s]", targetArr, targetIdx),
					Remediation:    fmt.Sprintf("Add defensive bounds guard: if len(%s) <= %s { return ..., errors.New(\"index out of range\") }", targetArr, targetIdx),
					MockPayload:    triggeringPayload,
					PathIDs:        vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func extractIndexAccess(fn *ssa.Function, instr ssa.Instruction) (string, string, int, ssa.Value) {
	pos := instr.Pos()
	if !pos.IsValid() {
		return "", "", 0, nil
	}
	line := fn.Prog.Fset.Position(pos).Line

	switch v := instr.(type) {
	case *ssa.IndexAddr:
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X
		}
	case *ssa.Index:
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X
		}
	case *ssa.Lookup:
		// Slices/strings lookup
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X
		}
	}

	return "", "", 0, nil
}

func isIndexable(t types.Type) bool {
	if t == nil {
		return false
	}
	underlying := t.Underlying()
	switch underlying.(type) {
	case *types.Slice, *types.Array:
		return true
	case *types.Basic:
		if b, ok := underlying.(*types.Basic); ok && b.Info()&types.IsString != 0 {
			return true
		}
	case *types.Pointer:
		if ptr, ok := underlying.(*types.Pointer); ok {
			return isIndexable(ptr.Elem())
		}
	}
	return false
}

func resolveIndexString(v ssa.Value) string {
	if c, ok := v.(*ssa.Const); ok && c.Value != nil {
		if c.Value.Kind() == constant.Int {
			return c.Value.String()
		}
	}
	name := cfg.ResolveOperandName(v)
	if name != "" {
		return name
	}
	return v.Name()
}

func hasLengthGuard(conditions []cfg.Condition, arrName string, idxStr string) bool {
	cleanArr := strings.TrimPrefix(arrName, "*")
	for _, c := range conditions {
		src := c.Source
		// e.g. len(items) > 0, len(items) != 0, len(items) >= 1
		if strings.Contains(src, "len("+cleanArr+")") || strings.Contains(c.LHS, cleanArr) {
			if c.Op == ">" || c.Op == "!=" || c.Op == ">=" {
				return true
			}
		}
	}
	return false
}

func buildBoundsCheckSMT(conditions []cfg.Condition, arrName string, idxStr string) string {
	script := smt.TranslateToSMT(conditions)
	var b strings.Builder
	b.WriteString(script)

	cleanArr := strings.ReplaceAll(arrName, ".", "_")
	cleanArr = strings.TrimPrefix(cleanArr, "*")

	if !strings.Contains(script, "len_"+cleanArr) {
		b.WriteString(fmt.Sprintf("(declare-const len_%s Int)\n", cleanArr))
		b.WriteString(fmt.Sprintf("(assert (>= len_%s 0))\n", cleanArr))
	}

	if idx, err := strconv.Atoi(idxStr); err == nil {
		// Constant index (e.g. items[0] requires len > 0)
		b.WriteString(fmt.Sprintf("(assert (<= len_%s %d))\n", cleanArr, idx))
	} else {
		cleanIdx := strings.ReplaceAll(idxStr, ".", "_")
		if !strings.Contains(script, cleanIdx) {
			b.WriteString(fmt.Sprintf("(declare-const %s Int)\n", cleanIdx))
		}
		b.WriteString(fmt.Sprintf("(assert (or (< %s 0) (>= %s len_%s)))\n", cleanIdx, cleanIdx, cleanArr))
	}

	b.WriteString("(check-sat)\n(get-model)\n")
	return b.String()
}

func synthesizeBoundsPayload(model map[string]string, arrName string, idxStr string) map[string]any {
	payload := make(map[string]any)
	cleanArr := strings.TrimPrefix(arrName, "*")
	payload[cleanArr] = []any{}
	payload["index"] = idxStr
	for k, v := range model {
		if strings.HasPrefix(k, "len_") {
			payload[k] = v
		}
	}
	return payload
}
