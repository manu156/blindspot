package verifier

import "github.com/manu/blindspot/internal/cfg"

type Category = cfg.BlindspotCategory

const (
	CategoryCrash        = cfg.CategoryCrash
	CategoryResourceLeak = cfg.CategoryResourceLeak
	CategoryCorrectness  = cfg.CategoryCorrectness
	CategoryLogicGap     = cfg.CategoryLogicGap
)

type Severity = cfg.BlindspotSeverity

const (
	SeverityCritical = cfg.SeverityCritical
	SeverityHigh     = cfg.SeverityHigh
	SeverityWarning  = cfg.SeverityWarning
	SeverityInfo     = cfg.SeverityInfo
)

type Confidence = cfg.BlindspotConfidence

const (
	ConfidenceProven    = cfg.ConfidenceProven
	ConfidencePotential = cfg.ConfidencePotential
)

type Exposure = cfg.BlindspotExposure

const (
	ExposureReachable     = cfg.ExposureReachable
	ExposureUnshieldedAPI = cfg.ExposureUnshieldedAPI
	ExposureInternal      = cfg.ExposureInternal
)

// Issue represents an unhandled or missing branch condition.
type Issue struct {
	ID             string         `json:"id"`
	Category       Category       `json:"category"`
	Type           string         `json:"type"`       // "nil_dereference", "unchecked_error", "rollback_leak", "silent_fallthrough"
	Subtype        string         `json:"subtype,omitempty"` // "error_swallow", "omitted_case", "flow_split"
	Confidence     Confidence     `json:"confidence"` // "proven" vs "potential"
	Severity       Severity       `json:"severity"`   // "critical", "high", "warning", "info"
	Exposure       Exposure       `json:"exposure"`   // "reachable", "unshielded_api", "internal"
	ExposureReason string         `json:"exposure_reason,omitempty"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Line           int            `json:"line"`
	Target         string         `json:"target,omitempty"`
	Remediation    string         `json:"remediation,omitempty"`
	MockPayload    map[string]any `json:"mock_payload,omitempty"`
	PathIDs        []string       `json:"path_ids,omitempty"`
	NodeID         string         `json:"node_id,omitempty"`
}

// VerificationResult aggregates all discovered blindspot issues for a function.
type VerificationResult struct {
	Function      string  `json:"function"`
	Total         int     `json:"total"`
	Proven        int     `json:"proven"`
	Potential     int     `json:"potential"`
	Reachable     int     `json:"reachable"`
	UnshieldedAPI int     `json:"unshielded_api"`
	Issues        []Issue `json:"issues"`
}

// Helper to convert internal Issue to cfg.BlindspotIssue
func (i Issue) ToCFG() cfg.BlindspotIssue {
	return cfg.BlindspotIssue{
		ID:             i.ID,
		Category:       i.Category,
		Type:           i.Type,
		Subtype:        i.Subtype,
		Confidence:     i.Confidence,
		Severity:       i.Severity,
		Exposure:       i.Exposure,
		ExposureReason: i.ExposureReason,
		Title:          i.Title,
		Description:    i.Description,
		Line:           i.Line,
		Target:         i.Target,
		Remediation:    i.Remediation,
		MockPayload:    i.MockPayload,
		PathIDs:        i.PathIDs,
		NodeID:         i.NodeID,
	}
}
