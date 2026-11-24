package testdata

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type BatchRequest struct {
	Tasks []string
	Tags  map[string]string
}

type CustomEvent struct {
	ID      string
	Payload string
}

// ProcessBatchTasks demonstrates Slice Bounds Out-of-Range:
// Accessing tasks[0] without checking len(tasks) > 0.
func ProcessBatchTasks(req *BatchRequest) (string, error) {
	if req == nil {
		return "", errors.New("request cannot be nil")
	}

	// BLINDSPOT: tasks[0] dereferences index 0 without length guard!
	// If tasks is empty slice ([]string{}), runtime index out of range panic occurs!
	first := req.Tasks[0]

	return fmt.Sprintf("TASK-%s", first), nil
}

// DispatchEvent demonstrates Unsafe Type Assertion:
// Direct type assertion evt.(CustomEvent) without comma-ok idiom.
func DispatchEvent(evt any) (string, error) {
	if evt == nil {
		return "", errors.New("event cannot be nil")
	}

	// BLINDSPOT: direct type assertion without comma-ok!
	// If dynamic type is not CustomEvent, Go panics: interface conversion panic.
	custom := evt.(CustomEvent)

	return custom.ID, nil
}

// RecordMetrics demonstrates Nil Map Assignment:
// Assigning req.Tags[key] = val without checking if req.Tags == nil.
func RecordMetrics(req *BatchRequest, key string, val string) error {
	if req == nil {
		return errors.New("request cannot be nil")
	}
	if key == "" {
		return errors.New("key cannot be empty")
	}

	// BLINDSPOT: writing to req.Tags without checking if req.Tags == nil!
	// In Go, writing to a nil map triggers fatal runtime panic.
	req.Tags[key] = val

	return nil
}

// EvaluatePermission demonstrates short-circuit boolean assignment:
// canDelete := hasRole || isOwner.
// Must NOT be flagged as a silent fallthrough because it is an expression, not a control statement.
func EvaluatePermission(hasRole, isOwner bool) bool {
	canDelete := hasRole || isOwner
	return canDelete
}

// FetchWithTimeout demonstrates Context Cancel Leak:
// context.WithTimeout called without defer cancel(), exiting on error without cancel().
func FetchWithTimeout(parent context.Context, timeoutMs int) (string, error) {
	if timeoutMs <= 0 {
		return "", errors.New("timeout must be positive")
	}

	ctx, cancel := context.WithTimeout(parent, time.Duration(timeoutMs)*time.Millisecond)
	_ = ctx

	// BLINDSPOT: cancel is not deferred!
	// If an error occurs, cancel() is never called, leaking timers and goroutines.
	if timeoutMs > 10000 {
		return "", errors.New("timeout too large")
	}

	cancel()
	return "OK", nil
}

// DemonstrateErrorSwallow demonstrates an unhandled error fallthrough (error_swallow).
func DemonstrateErrorSwallow(err error) string {
	msg := "initial"
	if err != nil {
		msg = "failed"
	}
	return msg
}

// DemonstrateSwitchOmittedCase demonstrates a missing case in a dispatch switch statement (omitted_case).
func DemonstrateSwitchOmittedCase(mode string) int {
	val := 0
	switch mode {
	case "fast":
		val = 1
	case "slow":
		// omitted case falls through into normal execution
	}
	return val
}

// DemonstrateDomainFlowSplit demonstrates an intentional domain pagination/state split (flow_split).
func DemonstrateDomainFlowSplit(page int) string {
	prefix := "base"
	if page > 1 {
		prefix = fmt.Sprintf("base-page-%d", page)
	}
	return prefix
}

// DemonstrateDiscardedReturnError demonstrates returning nil error when err != nil (discarded_return_error).
func DemonstrateDiscardedReturnError(err error) (string, error) {
	if err != nil {
		// BLINDSPOT: error swallowed via explicit return nil
		return "", nil
	}
	return "ok", nil
}

// DemonstrateSafeFallbackReturn demonstrates returning a valid non-nil fallback object when err != nil.
func DemonstrateSafeFallbackReturn(err error) (*CustomEvent, error) {
	if err != nil {
		// Safe: returns valid fallback object, intentional fallback
		return &CustomEvent{ID: "fallback"}, nil
	}
	return &CustomEvent{ID: "primary"}, nil
}
