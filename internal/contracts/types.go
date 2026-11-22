package contracts

// FrameworkConfig defines environmental contracts and invariants provided by a Go framework.
type FrameworkConfig struct {
	Name               string              `yaml:"name"`
	Package            string              `yaml:"package"`
	Description        string              `yaml:"description"`
	InjectedParameters []InjectedParameter `yaml:"injected_parameters"`
	Handlers           []HandlerRule       `yaml:"handlers"`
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

// ProjectConfig defines project-level framework activations and custom invariants.
type ProjectConfig struct {
	Name       string           `yaml:"name"`
	Frameworks []string         `yaml:"frameworks"`
	Contracts  ProjectContracts `yaml:"contracts"`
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
