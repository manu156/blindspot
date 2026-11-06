package smt

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const z3Timeout = 10 * time.Second

// SolverResult represents the Z3 satisfiability result.
type SolverResult string

const (
	Sat     SolverResult = "sat"
	Unsat   SolverResult = "unsat"
	Unknown SolverResult = "unknown"
	Error   SolverResult = "error"
)

// CheckSAT sends an SMT-LIB2 script to Z3 and returns the result.
func CheckSAT(ctx context.Context, smtScript string) (SolverResult, error) {
	res, _, err := CheckSATWithModel(ctx, smtScript)
	return res, err
}

// CheckSATWithModel sends an SMT-LIB2 script with (get-model) to Z3, returning the satisfiability and model constants.
func CheckSATWithModel(ctx context.Context, smtScript string) (SolverResult, map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, z3Timeout)
	defer cancel()

	// Ensure (get-model) is requested if sat
	script := smtScript
	if !strings.Contains(script, "(get-model)") {
		script = strings.TrimSpace(script) + "\n(get-model)\n"
	}

	cmd := exec.CommandContext(ctx, "z3", "-in", "-smt2", "-T:5")
	cmd.Stdin = strings.NewReader(script)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	output := strings.TrimSpace(stdout.String())
	lines := strings.Split(output, "\n")
	if len(lines) == 0 {
		return Unknown, nil, nil
	}

	firstLine := strings.TrimSpace(lines[0])
	var result SolverResult

	switch firstLine {
	case "sat":
		result = Sat
	case "unsat":
		return Unsat, nil, nil
	case "unknown":
		return Unknown, nil, nil
	default:
		// Search in all lines in case comments or warnings precede result
		for _, line := range lines {
			t := strings.TrimSpace(line)
			if t == "sat" {
				result = Sat
				break
			}
			if t == "unsat" {
				return Unsat, nil, nil
			}
			if t == "unknown" {
				return Unknown, nil, nil
			}
		}
	}

	if result != Sat {
		if err != nil {
			if strings.Contains(err.Error(), "executable file not found") {
				return Error, nil, fmt.Errorf("z3 not found in PATH. Install with: sudo apt-get install z3")
			}
			return Error, nil, fmt.Errorf("z3 failed: %s (stderr: %s)", err, stderr.String())
		}
		return Unknown, nil, nil
	}

	model := parseZ3Model(output)
	return Sat, model, nil
}

// parseZ3Model parses "(define-fun varName () Type val)" blocks from Z3 output.
func parseZ3Model(output string) map[string]string {
	model := make(map[string]string)
	lines := strings.Split(output, "\n")

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "(define-fun ") {
			parts := strings.Fields(line)
			if len(parts) >= 4 {
				varName := parts[1]
				// Look for value on same line or next line
				if len(parts) >= 5 && parts[len(parts)-1] != ")" {
					val := strings.TrimSuffix(parts[len(parts)-1], ")")
					model[varName] = strings.Trim(val, "\"")
				} else if i+1 < len(lines) {
					nextLine := strings.TrimSpace(lines[i+1])
					val := strings.TrimSuffix(nextLine, ")")
					val = strings.TrimSpace(val)
					model[varName] = strings.Trim(val, "\"")
					i++
				}
			}
		}
	}
	return model
}

// Z3Available checks if Z3 is installed and accessible.
func Z3Available() bool {
	_, err := exec.LookPath("z3")
	return err == nil
}
