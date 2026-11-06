package cfg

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
	File       string          `json:"file"`
	Function   string          `json:"function"`
	TotalPaths int             `json:"total_paths"`
	Paths      []ExecutionPath `json:"paths"`
}

// GuardCheckStep represents a single check inside a merged guard pipeline.
type GuardCheckStep struct {
	ID          string `json:"id"`
	Condition   string `json:"condition"`
	FailureExit string `json:"failure_exit"`
	CodeLines   [2]int `json:"code_lines"`
}

// Milestone is a node in the execution graph.
type Milestone struct {
	ID                string           `json:"id"`
	Label             string           `json:"label"`
	Type              string           `json:"type"` // "guard", "guard_pipeline", "business_logic", "error_exit", "side_effect"
	FailureExit       string           `json:"failure_exit,omitempty"`
	ErrorBlockID      string           `json:"error_block_id,omitempty"`
	ConditionsSummary string           `json:"conditions_summary,omitempty"`
	GuardSteps        []GuardCheckStep `json:"guard_steps,omitempty"`
	MockInput         any              `json:"mock_input,omitempty"`
	CodeLines         [2]int           `json:"code_lines"`
	PathIDs           []string         `json:"path_ids"`
}

// MilestoneEdge connects two nodes in the execution graph.
type MilestoneEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label,omitempty"`
	EdgeType string `json:"edge_type"` // "success", "error", "fallthrough"
}

// MilestoneGraph is the complete execution graph.
type MilestoneGraph struct {
	FunctionName string          `json:"function_name"`
	Summary      string          `json:"summary"`
	Milestones   []Milestone     `json:"milestones"`
	Edges        []MilestoneEdge `json:"edges"`
}
