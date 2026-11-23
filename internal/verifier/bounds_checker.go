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
			targetArr, targetIdx, line, arrVal, idxVal := extractIndexAccess(fn, instr)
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
				if hasLengthGuard(path.Conditions, arrVal, idxVal, targetArr, targetIdx) {
					continue
				}

				// Formulate SMT check: path.Conditions AND (len(targetArr) <= targetIdx)
				smtScript := buildBoundsCheckSMT(path.Conditions, arrVal, idxVal, targetArr, targetIdx)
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

func extractIndexAccess(fn *ssa.Function, instr ssa.Instruction) (string, string, int, ssa.Value, ssa.Value) {
	pos := instr.Pos()
	if !pos.IsValid() {
		return "", "", 0, nil, nil
	}
	line := fn.Prog.Fset.Position(pos).Line

	switch v := instr.(type) {
	case *ssa.IndexAddr:
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X, v.Index
		}
	case *ssa.Index:
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X, v.Index
		}
	case *ssa.Lookup:
		// Slices/strings lookup
		if isIndexable(v.X.Type()) {
			arr := cfg.ResolveOperandName(v.X)
			idx := resolveIndexString(v.Index)
			return arr, idx, line, v.X, v.Index
		}
	}

	return "", "", 0, nil, nil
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

func hasLengthGuard(conditions []cfg.Condition, arrVal ssa.Value, idxVal ssa.Value, arrName string, idxStr string) bool {
	targetIdxInt, err := strconv.Atoi(idxStr)
	hasIntIdx := err == nil

	arrSym := ""
	if arrVal != nil {
		arrSym = cfg.ValueSymbol(arrVal)
	}

	idxSym := ""
	if idxVal != nil {
		idxSym = cfg.ValueSymbol(idxVal)
	}

	for _, c := range conditions {
		// Case A: Index variable upper-bound check: e.g. for loop condition "idx < len(arr)"
		if (c.Op == "<" || c.Op == "LSS") && idxVal != nil && arrVal != nil {
			if (c.LHSValue == idxVal || (idxSym != "" && c.LHSSymbol == idxSym)) &&
				(c.SliceValue == arrVal || (arrSym != "" && c.RHSSymbol == "len_"+arrSym)) {
				return true
			}
		}

		isGuardingArray := false

		// 1. Canonical SSA Value equality: condition constrained the exact same slice value
		if arrVal != nil && c.SliceValue != nil && c.SliceValue == arrVal {
			isGuardingArray = true
		} else if arrSym != "" && c.LHSSymbol == "len_"+arrSym {
			// 2. Canonical symbol identity
			isGuardingArray = true
		} else {
			// 3. Fallback: string matching on cleaned array name
			cleanArr := strings.TrimPrefix(arrName, "*")
			if strings.Contains(c.Source, "len("+cleanArr+")") || strings.Contains(c.LHS, cleanArr) {
				isGuardingArray = true
			}
		}

		if !isGuardingArray {
			continue
		}

		// Evaluate if the guard proves index validity:
		// e.g. len(items) != 0, len(items) > 0, len(items) >= 1
		if c.Op == "!=" || c.Op == "NEQ" {
			if (c.RHS == "0" || c.RHSSymbol == "0") && hasIntIdx && targetIdxInt == 0 {
				return true
			}
		}
		if c.Op == ">" || c.Op == "GTR" {
			if rhsInt, err := strconv.Atoi(c.RHS); err == nil {
				if hasIntIdx && targetIdxInt <= rhsInt {
					return true
				}
			}
		}
		if c.Op == ">=" || c.Op == "GEQ" {
			if rhsInt, err := strconv.Atoi(c.RHS); err == nil {
				if hasIntIdx && targetIdxInt < rhsInt {
					return true
				}
			}
		}
		if c.Op == "==" || c.Op == "EQL" {
			if rhsInt, err := strconv.Atoi(c.RHS); err == nil {
				if hasIntIdx && targetIdxInt < rhsInt {
					return true
				}
			}
		}
	}
	return false
}

func buildBoundsCheckSMT(conditions []cfg.Condition, arrVal ssa.Value, idxVal ssa.Value, arrName string, idxStr string) string {
	script := smt.TranslateToSMT(conditions)
	var b strings.Builder
	b.WriteString(script)

	cleanArr := ""
	if arrVal != nil {
		cleanArr = cfg.ValueSymbol(arrVal)
	}
	if cleanArr == "" {
		cleanArr = strings.ReplaceAll(arrName, ".", "_")
		cleanArr = strings.TrimPrefix(cleanArr, "*")
		cleanArr = smt.SanitizeName(cleanArr)
	}

	lenVar := "len_" + cleanArr
	if !strings.Contains(script, lenVar) {
		b.WriteString(fmt.Sprintf("(declare-const %s Int)\n", lenVar))
		b.WriteString(fmt.Sprintf("(assert (>= %s 0))\n", lenVar))
	}

	if idx, err := strconv.Atoi(idxStr); err == nil {
		// Constant index (e.g. items[0] requires len > 0, so vulnerable when len <= idx)
		b.WriteString(fmt.Sprintf("(assert (<= %s %d))\n", lenVar, idx))
	} else {
		cleanIdx := ""
		if idxVal != nil {
			cleanIdx = cfg.ValueSymbol(idxVal)
		}
		if cleanIdx == "" {
			cleanIdx = smt.SanitizeName(idxStr)
		}
		if !strings.Contains(script, cleanIdx) {
			b.WriteString(fmt.Sprintf("(declare-const %s Int)\n", cleanIdx))
		}
		b.WriteString(fmt.Sprintf("(assert (or (< %s 0) (>= %s %s)))\n", cleanIdx, cleanIdx, lenVar))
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
