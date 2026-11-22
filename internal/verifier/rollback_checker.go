package verifier

import (
	"fmt"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

// MutationEffect represents a state-mutating operation and its required compensation.
type MutationEffect struct {
	Name           string
	Line           int
	Compensations  []string
	InstructionPos int
}

var mutatingActionKeywords = map[string][]string{
	"charge":    {"refund", "cancel", "void"},
	"pay":       {"refund", "revert"},
	"deduct":    {"refund", "revert", "credit"},
	"reserve":   {"release", "cancel", "unreserve"},
	"lock":      {"unlock"},
	"begin":     {"rollback"},
	"allocate":  {"deallocate", "free", "release"},
	"provision": {"deprovision", "delete", "destroy"},
	"create":    {"delete", "remove", "destroy", "cleanup"},
	"mount":     {"unmount", "umount"},
}

// checkRollbackLeaks checks if an error exit path executed a state mutation without rolling it back.
func checkRollbackLeaks(fn *ssa.Function, paths []cfg.ExecutionPath) []Issue {
	var issues []Issue
	seenLeaks := make(map[string]bool)

	// Step 1: Detect all mutation calls in the function
	var mutations []MutationEffect
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}

			calleeName := extractCallName(call)
			if calleeName == "" {
				continue
			}

			lower := strings.ToLower(calleeName)
			for keyword, compensations := range mutatingActionKeywords {
				if strings.Contains(lower, keyword) && !isCompensationName(lower) {
					pos := call.Pos()
					line := fn.Prog.Fset.Position(pos).Line
					mutations = append(mutations, MutationEffect{
						Name:          calleeName,
						Line:          line,
						Compensations: compensations,
					})
					break
				}
			}
		}
	}

	if len(mutations) == 0 {
		return nil
	}

	// Step 2: Check each error-returning path that executes after a mutation
	for _, path := range paths {
		if !isErrorTerminal(path) {
			continue
		}

		for _, mutation := range mutations {
			// Check if this path executes past the mutation line AND the mutation succeeded
			// (i.e. path does not exit immediately at the mutation's error return block)
			if path.LineRange[0] <= mutation.Line && path.LineRange[1] > mutation.Line+3 {
				// Does this path call any compensation function?
				if !pathHasCompensation(fn, path, mutation.Compensations) {
					leakKey := fmt.Sprintf("%s:%d", mutation.Name, mutation.Line)
					if seenLeaks[leakKey] {
						continue
					}
					seenLeaks[leakKey] = true
					exposure, exposureReason := ResolveIssueExposure(fn, nil, "rollback_leak")

					issues = append(issues, Issue{
						ID:             fmt.Sprintf("blindspot_rollback_%d", mutation.Line),
						Category:       CategoryResourceLeak,
						Type:           "rollback_leak",
						Confidence:     ConfidenceProven,
						Severity:       SeverityHigh,
						Exposure:       exposure,
						ExposureReason: exposureReason,
						Title:          fmt.Sprintf("⚠️ Uncompensated Side Effect: %s()", mutation.Name),
						Description:    fmt.Sprintf("State mutation '%s()' was executed at line %d, but if a subsequent failure occurs, no compensating rollback (%s) is invoked before returning error.", mutation.Name, mutation.Line, strings.Join(mutation.Compensations, "/")),
						Line:           mutation.Line,
						Target:         mutation.Name,
						Remediation:    fmt.Sprintf("Add rollback handler: on subsequent failure after %s(), invoke compensating rollback before returning.", mutation.Name),
						PathIDs:        []string{path.ID},
					})
				}
			}
		}
	}

	return issues
}

func extractCallName(call *ssa.Call) string {
	common := call.Common()
	if common == nil {
		return ""
	}
	if common.StaticCallee() != nil {
		return common.StaticCallee().Name()
	}
	if common.Method != nil {
		return common.Method.Name()
	}
	return common.Value.Name()
}

func isCompensationName(name string) bool {
	return strings.Contains(name, "refund") ||
		strings.Contains(name, "release") ||
		strings.Contains(name, "unlock") ||
		strings.Contains(name, "rollback") ||
		strings.Contains(name, "cancel")
}

func isErrorTerminal(p cfg.ExecutionPath) bool {
	for _, ret := range p.ReturnValues {
		if strings.Contains(ret, "Error") || strings.Contains(ret, "err") || strings.Contains(ret, "Errorf") {
			return true
		}
	}
	return false
}

func pathHasCompensation(fn *ssa.Function, path cfg.ExecutionPath, compensations []string) bool {
	for _, bID := range path.BlockIDs {
		if bID < 0 || bID >= len(fn.Blocks) {
			continue
		}
		block := fn.Blocks[bID]
		if block == nil {
			continue
		}
		for _, instr := range block.Instrs {
			if call, ok := instr.(*ssa.Call); ok {
				name := strings.ToLower(extractCallName(call))
				for _, comp := range compensations {
					if strings.Contains(name, comp) {
						return true
					}
				}
			}
		}
	}
	return false
}
