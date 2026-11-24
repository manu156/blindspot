package contracts

// FrameworkConfig defines environmental contracts and invariants provided by a Go framework.
type FrameworkConfig struct {
	Name               string              `yaml:"name"`
	Package            string              `yaml:"package"`
	Description        string              `yaml:"description"`
	InjectedParameters []InjectedParameter `yaml:"injected_parameters"`
	Handlers           []HandlerRule       `yaml:"handlers"`
	Logging            LoggingConfig       `yaml:"logging"`
}

// LoggingConfig defines logging packages and methods for error consumption analysis.
type LoggingConfig struct {
	Packages []string `yaml:"packages"`
	Methods  []string `yaml:"methods"`
}

// InjectedParameter specifies a type guaranteed non-nil by the framework runtime.
type InjectedParameter struct {
	Type        string `yaml:"type"`
	Description string `yaml:"description"`
}

// HandlerRule defines function signature patterns recognized as framework entry points.
type HandlerRule struct {
	Description    string   `yaml:"description"`
	Params         []string `yaml:"params"`
	ReceiverNonNil bool     `yaml:"receiver_non_nil"`
}

// LibraryContract defines contracts for functions and methods in a package (stdlib or third-party).
type LibraryContract struct {
	Package     string                    `yaml:"package"`
	Description string                    `yaml:"description"`
	Functions   []LibraryFunctionContract `yaml:"functions"`
}

// LibraryFunctionContract specifies contracts for a specific function or method.
type LibraryFunctionContract struct {
	Name        string         `yaml:"name"`
	Returns     map[int]string `yaml:"returns"`      // index -> "non_nil"
	IgnoreError bool           `yaml:"ignore_error"` // true if error return may safely be ignored (e.g. fmt.Println)
}

// ProjectConfig defines project-level framework activations and custom invariants.
type ProjectConfig struct {
	Name       string            `yaml:"name"`
	Frameworks []string          `yaml:"frameworks"`
	Libraries  []LibraryContract `yaml:"libraries"`
	Contracts  ProjectContracts  `yaml:"contracts"`
	Analysis   AnalysisConfig    `yaml:"analysis"`
}

// AnalysisConfig defines analysis mode and exposure reporting preferences.
type AnalysisConfig struct {
	Mode                      string          `yaml:"mode"` // "app" (default) or "library"
	Exposure                  ExposureConfig  `yaml:"exposure"`
	SuppressLoggedFallthrough *bool           `yaml:"suppress_logged_fallthrough"` // default: true
	Logging                   LoggingConfig   `yaml:"logging"`
	LogicGaps                 LogicGapsConfig `yaml:"logic_gaps"`
}

// LogicGapsConfig defines preferences for logic gap and fallthrough analysis.
type LogicGapsConfig struct {
	ReportDomainFlowSplits *bool             `yaml:"report_domain_flow_splits"` // default: true (zero false negatives)
	Suppress               []SuppressionRule `yaml:"suppress"`
}

// SuppressionRule specifies an intentional branch or pattern exempted from reporting.
type SuppressionRule struct {
	EntryPoint string `yaml:"entry_point"` // function/method name or substring match
	Line       int    `yaml:"line"`        // optional line number (0 = all lines in entry point)
	Reason     string `yaml:"reason"`
}

// ExposureConfig controls how unshielded API and exposure levels are reported.
type ExposureConfig struct {
	ReportUnshieldedAPI       *bool    `yaml:"report_unshielded_api"`
	IgnoreUnshieldedReceivers []string `yaml:"ignore_unshielded_receivers"` // e.g. ["*Req", "*DTO"]
}

// ProjectContracts defines custom invariants declared by a project.
type ProjectContracts struct {
	NonNilTypes       []string          `yaml:"non_nil_types"`
	InjectedReceivers InjectedReceivers `yaml:"injected_receivers"`
}

// InjectedReceivers lists packages and types whose struct receivers are managed by DI.
type InjectedReceivers struct {
	Packages []string `yaml:"packages"`
	Types    []string `yaml:"types"`
}
