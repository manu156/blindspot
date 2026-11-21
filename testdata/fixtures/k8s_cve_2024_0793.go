package testdata

import (
	"errors"
)

// HPAScalingPolicy is a single scaling rate policy rule.
type HPAScalingPolicy struct {
	Type          string
	Value         int32
	PeriodSeconds int32
}

// HPAScalingRules defines the scaling behavior for one direction (scaleUp or scaleDown).
type HPAScalingRules struct {
	StabilizationWindowSeconds *int32
	SelectPolicy               *string
	Policies                   []HPAScalingPolicy
}

// HPAScalingBehavior configures the scaling behavior for the pod autoscaler.
type HPAScalingBehavior struct {
	ScaleUp   *HPAScalingRules
	ScaleDown *HPAScalingRules
}

// HPASpec represents the spec of a Kubernetes HorizontalPodAutoscaler (v2).
type HPASpec struct {
	MinReplicas *int32
	MaxReplicas int32
	Behavior    *HPAScalingBehavior
}

// ComputeStabilizationWindow replicates the Horizontal Pod Autoscaler controller logic
// from Kubernetes (pkg/controller/podautoscaler/horizontal.go) that was vulnerable to
// CVE-2024-0793 (GHSA-h7wq-jj8r-qm7p, CVSS 7.7 High).
//
// Root Cause:
// The controller checked if `spec.Behavior != nil`, but assumed `spec.Behavior.ScaleUp`
// would always be present if `isScaleUp` was true. When an HPA manifest only defined
// `scaleDown` or omitted `scaleUp`, dereferencing `spec.Behavior.ScaleUp` triggered
// a nil pointer dereference, crashing kube-controller-manager into an infinite restart churn.
func ComputeStabilizationWindow(spec *HPASpec, isScaleUp bool) (int32, error) {
	if spec == nil {
		return 0, errors.New("spec is required")
	}

	if spec.MaxReplicas <= 0 {
		return 0, errors.New("maxReplicas must be positive")
	}

	// Developer guarded spec.Behavior != nil
	if spec.Behavior != nil {
		if isScaleUp {
			// VULNERABILITY (CVE-2024-0793):
			// spec.Behavior.ScaleUp is an optional pointer!
			// If scaleUp is omitted in YAML, rules is nil.
			rules := spec.Behavior.ScaleUp
			if rules.StabilizationWindowSeconds != nil {
				return *rules.StabilizationWindowSeconds, nil
			}
			return 0, nil
		} else {
			rules := spec.Behavior.ScaleDown
			if rules.StabilizationWindowSeconds != nil {
				return *rules.StabilizationWindowSeconds, nil
			}
			return 300, nil
		}
	}

	// Default stabilization window
	if isScaleUp {
		return 0, nil
	}
	return 300, nil
}
