package verifier

import "github.com/manu/blindspot/internal/cfg"

// Confidence distinguishes formally proven issues from heuristic/unconfirmed potential edge cases.
type Confidence string

const (
	ConfidenceProven    Confidence = "proven"    // Formally verified by Z3 SMT solver
	ConfidencePotential Confidence = "potential" // Heuristic / potential edge case (collapsed by default)
)

// Issue represents an unhandled or missing branch condition.
type Issue struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`       // "nil_dereference", "unchecked_error", "rollback_leak", "silent_fallthrough"
	Confidence  Confidence     `json:"confidence"` // "proven" vs "potential"
	Severity    string         `json:"severity"`   // "critical", "warning", "info"
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Line        int            `json:"line"`
	Target      string         `json:"target,omitempty"`
	Remediation string         `json:"remediation,omitempty"`
	MockPayload map[string]any `json:"mock_payload,omitempty"`
	PathIDs     []string       `json:"path_ids,omitempty"`
	NodeID      string         `json:"node_id,omitempty"`
}

// VerificationResult aggregates all discovered blindspot issues for a function.
type VerificationResult struct {
	Function   string  `json:"function"`
	Total      int     `json:"total"`
	Proven     int     `json:"proven"`
	Potential  int     `json:"potential"`
	Issues     []Issue `json:"issues"`
}

// Helper to convert internal Issue to cfg.BlindspotIssue
func (i Issue) ToCFG() cfg.BlindspotIssue {
	return cfg.BlindspotIssue{
		ID:          i.ID,
		Type:        i.Type,
		Confidence:  cfg.BlindspotConfidence(i.Confidence),
		Severity:    i.Severity,
		Title:       i.Title,
		Description: i.Description,
		Line:        i.Line,
		Target:      i.Target,
		Remediation: i.Remediation,
		MockPayload: i.MockPayload,
		PathIDs:     i.PathIDs,
		NodeID:      i.NodeID,
	}
}
