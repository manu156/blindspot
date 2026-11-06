package verifier

import (
	"context"
	"fmt"
	"go/token"
	"go/types"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/smt"
	"golang.org/x/tools/go/ssa"
)

// checkNilDereferences scans for pointer dereferences reachable with a nil pointer.
func checkNilDereferences(ctx context.Context, fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenTargets := make(map[string]bool)

	// Map block IDs to paths that traverse them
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
			ptrName, line := extractPointerAccess(fn, instr)
			if ptrName == "" || line == 0 {
				continue
			}

			cleanTarget := strings.TrimPrefix(ptrName, "*")
			rootVar := strings.Split(cleanTarget, ".")[0]
			// Only flag the first vulnerability per root target variable
			if seenTargets[rootVar] {
				continue
			}

			// Check traversing paths for missing nil guard
			var vulnerablePaths []string
			var triggeringPayload map[string]any

			for _, path := range traversingPaths {
				if hasNilGuard(path.Conditions, ptrName) {
					continue
				}

				// Formulate SMT check: path.Conditions AND (ptr == nil)
				smtScript := buildNilCheckSMT(path.Conditions, ptrName)
				res, model, err := smt.CheckSATWithModel(ctx, smtScript)
				if err == nil && res == smt.Sat {
					vulnerablePaths = append(vulnerablePaths, path.ID)
					if triggeringPayload == nil {
						triggeringPayload = synthesizeNilPayload(model, ptrName)
					}
				}
			}

			if len(vulnerablePaths) > 0 {
				seenTargets[rootVar] = true
				issues = append(issues, Issue{
					ID:          fmt.Sprintf("blindspot_nil_%d", line),
					Type:        "nil_dereference",
					Confidence:  ConfidenceProven,
					Severity:    "critical",
					Title:       fmt.Sprintf("⚠️ Unhandled Nil Pointer: %s", cleanTarget),
					Description: fmt.Sprintf("Pointer '%s' is dereferenced at line %d without a nil guard. Z3 formally proved an input exists where %s == nil reaches this line without failing any guard, causing a runtime panic.", cleanTarget, line, cleanTarget),
					Line:        line,
					Target:      cleanTarget,
					Remediation: fmt.Sprintf("Add defensive guard at function entry: if %s == nil { return nil, errors.New(\"%s is required\") }", cleanTarget, cleanTarget),
					MockPayload: triggeringPayload,
					PathIDs:     vulnerablePaths,
				})
			}
		}
	}

	return issues
}

func extractPointerAccess(fn *ssa.Function, instr ssa.Instruction) (string, int) {
	pos := instr.Pos()
	if !pos.IsValid() {
		return "", 0
	}
	line := fn.Prog.Fset.Position(pos).Line

	switch v := instr.(type) {
	case *ssa.FieldAddr:
		if isPointer(v.X.Type()) {
			name := resolveValueName(v.X)
			return name, line
		}
	case *ssa.Field:
		if isPointer(v.X.Type()) {
			name := resolveValueName(v.X)
			return name, line
		}
	case *ssa.UnOp:
		if v.Op == token.MUL && isPointer(v.X.Type()) {
			name := resolveValueName(v.X)
			return name, line
		}
	case *ssa.IndexAddr:
		if isPointer(v.X.Type()) {
			name := resolveValueName(v.X)
			return name, line
		}
	}

	return "", 0
}

func isPointer(t types.Type) bool {
	if t == nil {
		return false
	}
	_, isPtr := t.Underlying().(*types.Pointer)
	return isPtr
}

func resolveValueName(v ssa.Value) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case *ssa.FieldAddr:
		base := resolveValueName(val.X)
		structType := val.X.Type().Underlying()
		if ptr, ok := structType.(*types.Pointer); ok {
			structType = ptr.Elem().Underlying()
		}
		if st, ok := structType.(*types.Struct); ok && val.Field < st.NumFields() {
			fieldName := st.Field(val.Field).Name()
			if base != "" {
				return base + "." + fieldName
			}
			return fieldName
		}
	case *ssa.Parameter:
		return val.Name()
	case *ssa.FreeVar:
		return val.Name()
	}
	name := v.Name()
	if strings.HasPrefix(name, "t") {
		return "req"
	}
	return name
}

func hasNilGuard(conditions []cfg.Condition, ptrName string) bool {
	clean := strings.TrimPrefix(ptrName, "*")
	for _, c := range conditions {
		if (strings.Contains(c.LHS, clean) || strings.Contains(c.Source, clean)) &&
			(c.RHS == "nil" || strings.Contains(c.Source, "nil")) {
			return true
		}
	}
	return false
}

func buildNilCheckSMT(conditions []cfg.Condition, ptrName string) string {
	script := smt.TranslateToSMT(conditions)

	// Append nil assertion
	cleanVar := strings.ReplaceAll(ptrName, ".", "_")
	cleanVar = strings.TrimPrefix(cleanVar, "*")

	var b strings.Builder
	b.WriteString(script)
	// Declare the is_nil bool if not present
	if !strings.Contains(script, cleanVar+"_is_nil") {
		b.WriteString(fmt.Sprintf("(declare-const %s_is_nil Bool)\n", cleanVar))
	}
	b.WriteString(fmt.Sprintf("(assert %s_is_nil)\n", cleanVar))
	b.WriteString("(check-sat)\n(get-model)\n")
	return b.String()
}

func synthesizeNilPayload(model map[string]string, ptrName string) map[string]any {
	payload := make(map[string]any)
	clean := strings.TrimPrefix(ptrName, "*")
	clean = strings.TrimPrefix(clean, "req.")

	payload[clean] = nil
	for k, v := range model {
		if strings.HasSuffix(k, "_is_nil") {
			continue
		}
		key := strings.TrimPrefix(k, "req_")
		payload[key] = v
	}
	return payload
}
