package cfg

import "golang.org/x/tools/go/ssa"

// Condition represents a single branch predicate along an execution path.
type Condition struct {
	Raw        string `json:"raw"`
	Source     string `json:"source"`
	Op         string `json:"op"`
	LHS        string `json:"lhs"`
	RHS        string `json:"rhs"`
	LHSType    string `json:"lhs_type"`
	Negated    bool   `json:"negated"`
	SourceLine int    `json:"source_line"`

	// Canonical SSA Value Identity (Internal to Analysis & SMT)
	LHSValue   ssa.Value `json:"-"`
	RHSValue   ssa.Value `json:"-"`
	SliceValue ssa.Value `json:"-"` // If condition tests len(slice), the underlying slice value
	LHSSymbol  string    `json:"lhs_symbol,omitempty"`
	RHSSymbol  string    `json:"rhs_symbol,omitempty"`
}

// ExecutionPath represents one root-to-leaf traversal of the CFG.
type ExecutionPath struct {
	ID           string      `json:"id"`
	Conditions   []Condition `json:"conditions"`
	LineRange    [2]int      `json:"line_range"`
	Terminal     string      `json:"terminal"`
	ReturnValues []string    `json:"return_values"`
	BlockIDs     []int       `json:"block_ids"`
}

// AnalysisResult is the Phase 1 output.
type AnalysisResult struct {
	File          string          `json:"file"`
	Function      string          `json:"function"`
	FunctionRange [2]int          `json:"function_range"`
	TotalPaths    int             `json:"total_paths"`
	Paths         []ExecutionPath `json:"paths"`
}

// GuardCheckStep represents a single check inside a merged guard pipeline.
type GuardCheckStep struct {
	ID          string `json:"id"`
	Condition   string `json:"condition"`
	FailureExit string `json:"failure_exit"`
	CodeLines   [2]int `json:"code_lines"`
}

// BlindspotCategory defines high-level defect domain.
type BlindspotCategory string

const (
	CategoryCrash        BlindspotCategory = "crash"
	CategoryResourceLeak BlindspotCategory = "resource_leak"
	CategoryCorrectness  BlindspotCategory = "correctness"
	CategoryLogicGap     BlindspotCategory = "logic_gap"
)

// BlindspotSeverity defines the impact / blast radius of the defect.
type BlindspotSeverity string

const (
	SeverityCritical BlindspotSeverity = "critical"
	SeverityHigh     BlindspotSeverity = "high"
	SeverityWarning  BlindspotSeverity = "warning"
	SeverityInfo     BlindspotSeverity = "info"
)

// BlindspotConfidence distinguishes formally proven issues from potential/unconfirmed edge cases.
type BlindspotConfidence string

const (
	ConfidenceProven    BlindspotConfidence = "proven"    // Formally verified by Z3 SMT solver
	ConfidencePotential BlindspotConfidence = "potential" // Heuristic / potential edge case (collapsed by default)
)

// BlindspotExposure defines the reachability and scope of the defect.
type BlindspotExposure string

const (
	ExposureReachable     BlindspotExposure = "reachable"      // In-tree call site or entry point can trigger this
	ExposureUnshieldedAPI BlindspotExposure = "unshielded_api" // Exported boundary; safe in-tree, exploitable externally
	ExposureInternal      BlindspotExposure = "internal"       // Unexported private helper
)

// BlindspotIssue represents an unhandled, missing, or bypassed branch condition.
type BlindspotIssue struct {
	ID             string              `json:"id"`
	Category       BlindspotCategory   `json:"category"`
	Type           string              `json:"type"`       // "nil_dereference", "unchecked_error", "rollback_leak", "silent_fallthrough"
	Subtype        string              `json:"subtype,omitempty"` // "error_swallow", "omitted_case", "flow_split"
	Confidence     BlindspotConfidence `json:"confidence"` // "proven" vs "potential"
	Severity       BlindspotSeverity   `json:"severity"`   // "critical", "high", "warning", "info"
	Exposure       BlindspotExposure   `json:"exposure"`   // "reachable", "unshielded_api", "internal"
	ExposureReason string              `json:"exposure_reason,omitempty"`
	Title          string              `json:"title"`
	Description    string              `json:"description"`
	Line           int                 `json:"line"`
	Target         string              `json:"target,omitempty"`
	Remediation    string              `json:"remediation,omitempty"`
	MockPayload    map[string]any      `json:"mock_payload,omitempty"`
	PathIDs        []string            `json:"path_ids,omitempty"`
	NodeID         string              `json:"node_id,omitempty"`
}

// Milestone is a node in the execution graph.
type Milestone struct {
	ID                string           `json:"id"`
	Label             string           `json:"label"`
	Type              string           `json:"type"` // "guard", "guard_pipeline", "business_logic", "error_exit", "side_effect", "blindspot_ghost"
	FailureExit       string           `json:"failure_exit,omitempty"`
	ErrorBlockID      string           `json:"error_block_id,omitempty"`
	ConditionsSummary string           `json:"conditions_summary,omitempty"`
	GuardSteps        []GuardCheckStep `json:"guard_steps,omitempty"`
	MockInput         any              `json:"mock_input,omitempty"`
	CodeLines         [2]int           `json:"code_lines"`
	PathIDs           []string         `json:"path_ids"`
	Blindspots        []BlindspotIssue `json:"blindspots,omitempty"`
}

// MilestoneEdge connects two nodes in the execution graph.
type MilestoneEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label,omitempty"`
	EdgeType string `json:"edge_type"` // "success", "error", "fallthrough", "ghost"
}

// MilestoneGraph is the complete execution graph.
type MilestoneGraph struct {
	FunctionName string           `json:"function_name"`
	Summary      string           `json:"summary"`
	Milestones   []Milestone      `json:"milestones"`
	Edges        []MilestoneEdge  `json:"edges"`
	Blindspots   []BlindspotIssue `json:"blindspots,omitempty"`
}
