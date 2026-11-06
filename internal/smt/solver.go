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
	ctx, cancel := context.WithTimeout(ctx, z3Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "z3", "-in", "-smt2", "-T:5")
	cmd.Stdin = strings.NewReader(smtScript)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	output := strings.TrimSpace(stdout.String())
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "sat" {
			return Sat, nil
		}
		if trimmed == "unsat" {
			return Unsat, nil
		}
		if trimmed == "unknown" {
			return Unknown, nil
		}
	}

	if err != nil {
		if strings.Contains(err.Error(), "executable file not found") {
			return Error, fmt.Errorf("z3 not found in PATH. Install with: sudo apt-get install z3")
		}
		return Error, fmt.Errorf("z3 failed: %s (stderr: %s)", err, stderr.String())
	}

	return Unknown, nil
}

// Z3Available checks if Z3 is installed and accessible.
func Z3Available() bool {
	_, err := exec.LookPath("z3")
	return err == nil
}
