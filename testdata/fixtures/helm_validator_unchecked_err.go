package testdata

import (
	"errors"
	"fmt"
)

type ChartMetadata struct {
	Name    string
	Version string
}

func auditSecurityEvent(action string, target string) error {
	return errors.New("audit log daemon unavailable")
}

func parseChartYAML(data []byte) (*ChartMetadata, error) {
	if len(data) == 0 {
		return nil, errors.New("empty chart archive")
	}
	return &ChartMetadata{Name: "nginx", Version: "1.2.0"}, nil
}

// DeployChartRelease mimics Helm / Kubernetes release installation.
//
// Root Cause:
// In compliance and audit logging pipelines (like Helm / K8s admission controllers),
// auditSecurityEvent() records every release deployment for cluster compliance.
// Developer called auditSecurityEvent(), but discarded or forgot to check the returned error!
// The function reaches a successful return ("DEPLOYED-...", nil), silently dropping the audit failure!
func DeployChartRelease(rawYAML []byte, releaseName string) (string, error) {
	if releaseName == "" {
		return "", errors.New("releaseName is required")
	}

	chart, err := parseChartYAML(rawYAML)
	if err != nil {
		return "", fmt.Errorf("invalid chart: %w", err)
	}

	// BLINDSPOT: auditSecurityEvent returns error, but error is never checked!
	// Reaches successful return, silently bypassing security audit compliance!
	err = auditSecurityEvent("deploy", chart.Name)

	return fmt.Sprintf("DEPLOYED-%s-%s", releaseName, chart.Version), nil
}
