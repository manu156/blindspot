package contracts

import (
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
)

var globalRegistry *Registry

// GetActiveRegistry returns the active contract registry, initializing with defaults if unset.
func GetActiveRegistry() *Registry {
	if globalRegistry == nil {
		globalRegistry, _ = LoadProjectContracts("")
	}
	return globalRegistry
}

// SetActiveRegistry sets the active global contract registry.
func SetActiveRegistry(reg *Registry) {
	globalRegistry = reg
}

// Registry manages active framework and project contracts for verification.
type Registry struct {
	frameworks              map[string]*FrameworkConfig
	libraries               map[string]*LibraryContract
	guaranteedNonNilReturns map[string]map[int]bool // "pkg.func" -> retIdx -> true
	ignoredErrorCalls       map[string]bool         // "pkg.func" -> true or "func" -> true
	nonNilTypes             map[string]bool
	handlerRules            []HandlerRule
	injectedReceivers       InjectedReceivers
	analysisConfig          AnalysisConfig
}

// NewRegistry initializes an empty contract registry.
func NewRegistry() *Registry {
	return &Registry{
		frameworks:              make(map[string]*FrameworkConfig),
		libraries:               make(map[string]*LibraryContract),
		guaranteedNonNilReturns: make(map[string]map[int]bool),
		ignoredErrorCalls:       make(map[string]bool),
		nonNilTypes:             make(map[string]bool),
		analysisConfig: AnalysisConfig{
			Mode: "app",
		},
	}
}

// SetAnalysisConfig updates the analysis configuration.
func (r *Registry) SetAnalysisConfig(cfg AnalysisConfig) {
	r.analysisConfig = cfg
	if r.analysisConfig.Mode == "" {
		r.analysisConfig.Mode = "app"
	}
}

// GetAnalysisMode returns the configured analysis mode ("app" or "library").
func (r *Registry) GetAnalysisMode() string {
	if r.analysisConfig.Mode == "" {
		return "app"
	}
	return r.analysisConfig.Mode
}

// ShouldReportUnshieldedAPI returns whether unshielded API boundaries should be surfaced.
func (r *Registry) ShouldReportUnshieldedAPI() bool {
	if r.analysisConfig.Exposure.ReportUnshieldedAPI != nil {
		return *r.analysisConfig.Exposure.ReportUnshieldedAPI
	}
	// By default in app mode, we report them with exposure unshielded_api unless suppressed
	return true
}

// IsUnshieldedReceiverIgnored checks if a given receiver type matches an ignored pattern.
func (r *Registry) IsUnshieldedReceiverIgnored(typeName string) bool {
	for _, pattern := range r.analysisConfig.Exposure.IgnoreUnshieldedReceivers {
		if strings.HasPrefix(pattern, "*") {
			suffix := strings.TrimPrefix(pattern, "*")
			if strings.HasSuffix(typeName, suffix) {
				return true
			}
		} else if strings.EqualFold(pattern, typeName) {
			return true
		}
	}
	return false
}

// ShouldSuppressLoggedFallthrough returns whether fallthrough warnings should be suppressed
// when an error is logged and its companion values are safely unused. Defaults to true.
func (r *Registry) ShouldSuppressLoggedFallthrough() bool {
	if r.analysisConfig.SuppressLoggedFallthrough != nil {
		return *r.analysisConfig.SuppressLoggedFallthrough
	}
	return true
}

// ShouldReportDomainFlowSplits returns whether domain flow splits should be reported.
// Defaults to true (maintaining zero false negatives).
func (r *Registry) ShouldReportDomainFlowSplits() bool {
	if r.analysisConfig.LogicGaps.ReportDomainFlowSplits != nil {
		return *r.analysisConfig.LogicGaps.ReportDomainFlowSplits
	}
	return true
}

// IsLogicGapSuppressed checks whether a logic gap at fnName and line is explicitly suppressed.
func (r *Registry) IsLogicGapSuppressed(fnName string, line int) (bool, string) {
	for _, rule := range r.analysisConfig.LogicGaps.Suppress {
		if rule.Line != 0 && rule.Line != line {
			continue
		}
		if rule.EntryPoint != "" && !strings.Contains(fnName, rule.EntryPoint) {
			continue
		}
		return true, rule.Reason
	}
	return false, ""
}

// IsLoggingCall checks whether a call targets a logging function or method.
func (r *Registry) IsLoggingCall(call *ssa.Call) bool {
	if call == nil {
		return false
	}

	var pkgPath string
	var funcName string

	if callee := call.Common().StaticCallee(); callee != nil {
		if callee.Pkg != nil && callee.Pkg.Pkg != nil {
			pkgPath = callee.Pkg.Pkg.Path()
		}
		funcName = callee.Name()
	} else if method := call.Common().Method; method != nil {
		if method.Pkg() != nil {
			pkgPath = method.Pkg().Path()
		}
		funcName = method.Name()
	} else if call.Call.Value != nil {
		funcName = call.Call.Value.Name()
	}

	// 1. Check against framework / project configured logging patterns
	loggingCfg := r.GetLoggingConfig()
	for _, pkgPattern := range loggingCfg.Packages {
		if matchGlob(pkgPattern, pkgPath) {
			for _, methodPattern := range loggingCfg.Methods {
				if matchGlob(methodPattern, funcName) {
					return true
				}
			}
		}
	}

	// 2. Built-in universal ecosystem heuristics
	lowerPkg := strings.ToLower(pkgPath)
	lowerName := strings.ToLower(funcName)

	isLogPkg := strings.Contains(lowerPkg, "log") || strings.Contains(lowerPkg, "zap") || strings.Contains(lowerPkg, "telemetry")
	isLogVerb := strings.HasPrefix(lowerName, "error") || strings.HasPrefix(lowerName, "warn") ||
		strings.HasPrefix(lowerName, "info") || strings.HasPrefix(lowerName, "log") ||
		strings.HasPrefix(lowerName, "print") || strings.HasPrefix(lowerName, "report") ||
		strings.HasPrefix(lowerName, "record")

	if isLogPkg && isLogVerb {
		return true
	}

	// If method is explicitly named Error/Errorf/Warn/Warnf on any object:
	if lowerName == "error" || lowerName == "errorf" || lowerName == "errorln" || lowerName == "errorw" ||
		lowerName == "warn" || lowerName == "warnf" || lowerName == "warnln" || lowerName == "warnw" {
		return true
	}

	return false
}

// GetLoggingConfig returns the aggregated logging configuration from all active frameworks and project config.
func (r *Registry) GetLoggingConfig() LoggingConfig {
	var pkgs []string
	var methods []string

	for _, fw := range r.frameworks {
		pkgs = append(pkgs, fw.Logging.Packages...)
		methods = append(methods, fw.Logging.Methods...)
	}
	pkgs = append(pkgs, r.analysisConfig.Logging.Packages...)
	methods = append(methods, r.analysisConfig.Logging.Methods...)

	if len(methods) == 0 {
		methods = []string{"Error*", "Warn*", "Log*", "Print*", "Report*", "Record*"}
	}
	if len(pkgs) == 0 {
		pkgs = []string{"log", "log/slog", "go.uber.org/zap", "github.com/sirupsen/logrus", "github.com/rs/zerolog", "*log*", "*logger*"}
	}

	return LoggingConfig{
		Packages: pkgs,
		Methods:  methods,
	}
}

func matchGlob(pattern, s string) bool {
	pattern = strings.ToLower(pattern)
	s = strings.ToLower(s)
	if pattern == "*" || pattern == "" {
		return true
	}
	if strings.HasPrefix(pattern, "*") && strings.HasSuffix(pattern, "*") {
		return strings.Contains(s, strings.Trim(pattern, "*"))
	}
	if strings.HasPrefix(pattern, "*") {
		return strings.HasSuffix(s, strings.TrimPrefix(pattern, "*"))
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(s, strings.TrimSuffix(pattern, "*"))
	}
	return pattern == s
}

// RegisterFramework registers a framework and all its contract rules.
func (r *Registry) RegisterFramework(fw *FrameworkConfig) {
	if fw == nil {
		return
	}
	r.frameworks[fw.Name] = fw

	for _, p := range fw.InjectedParameters {
		clean := normalizeTypePattern(p.Type)
		r.nonNilTypes[clean] = true
	}

	for _, h := range fw.Handlers {
		r.handlerRules = append(r.handlerRules, h)
	}
}

// RegisterProjectContracts registers custom project-level invariants.
func (r *Registry) RegisterProjectContracts(c ProjectContracts) {
	for _, t := range c.NonNilTypes {
		clean := normalizeTypePattern(t)
		r.nonNilTypes[clean] = true
	}

	r.injectedReceivers.Packages = append(r.injectedReceivers.Packages, c.InjectedReceivers.Packages...)
	r.injectedReceivers.Types = append(r.injectedReceivers.Types, c.InjectedReceivers.Types...)
}

// RegisterInjectedPackages adds package paths whose receivers are injected by DI.
func (r *Registry) RegisterInjectedPackages(pkgs ...string) {
	for _, p := range pkgs {
		if p != "" {
			r.injectedReceivers.Packages = append(r.injectedReceivers.Packages, p)
		}
	}
}

// RegisterInjectedTypes adds types whose receivers are injected by DI.
func (r *Registry) RegisterInjectedTypes(types ...string) {
	for _, t := range types {
		if t != "" {
			r.injectedReceivers.Types = append(r.injectedReceivers.Types, t)
		}
	}
}

// RegisterLibrary registers a library contract and its function return/error rules.
func (r *Registry) RegisterLibrary(lib *LibraryContract) {
	if lib == nil {
		return
	}
	r.libraries[lib.Package] = lib

	for _, fn := range lib.Functions {
		key := lib.Package + "." + fn.Name
		if fn.IgnoreError {
			r.ignoredErrorCalls[key] = true
			r.ignoredErrorCalls[fn.Name] = true
		}
		for retIdx, retType := range fn.Returns {
			if strings.EqualFold(retType, "non_nil") || strings.EqualFold(retType, "non_null") {
				if r.guaranteedNonNilReturns[key] == nil {
					r.guaranteedNonNilReturns[key] = make(map[int]bool)
				}
				r.guaranteedNonNilReturns[key][retIdx] = true
			}
		}
	}
}

// IsGuaranteedNonNilReturn checks whether return value at retIdx of pkg.funcName is guaranteed non-nil.
func (r *Registry) IsGuaranteedNonNilReturn(pkgPath, funcName string, retIdx int) bool {
	if r == nil {
		return false
	}
	if pkgPath != "" {
		key := pkgPath + "." + funcName
		if retMap, ok := r.guaranteedNonNilReturns[key]; ok && retMap[retIdx] {
			return true
		}
		// Also match suffix for packages like "vendor/os/exec" or "os/exec"
		for regKey, retMap := range r.guaranteedNonNilReturns {
			if retMap[retIdx] && strings.HasSuffix(regKey, "."+funcName) {
				regPkg := strings.TrimSuffix(regKey, "."+funcName)
				if strings.HasSuffix(pkgPath, regPkg) || strings.HasSuffix(regPkg, pkgPath) {
					return true
				}
			}
		}
	}
	return false
}

// IsIgnoredErrorCall checks whether an unhandled error returned by pkg.funcName is explicitly ignorable.
func (r *Registry) IsIgnoredErrorCall(pkgPath, funcName string) bool {
	if r == nil {
		return false
	}
	if pkgPath != "" {
		key := pkgPath + "." + funcName
		if r.ignoredErrorCalls[key] {
			return true
		}
		for regKey := range r.ignoredErrorCalls {
			if strings.HasSuffix(regKey, "."+funcName) {
				regPkg := strings.TrimSuffix(regKey, "."+funcName)
				if strings.HasSuffix(pkgPath, regPkg) || strings.HasSuffix(regPkg, pkgPath) {
					return true
				}
			}
		}
	}
	// Also check simple function name if package is empty
	if r.ignoredErrorCalls[funcName] {
		return true
	}
	return false
}

// IsNonNilParameter checks whether a given SSA value represents a parameter guaranteed non-nil.
func (r *Registry) IsNonNilParameter(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil || fn.Signature == nil {
		return false
	}

	// 1. Identify which parameter `val` corresponds to
	paramIdx := r.resolveParameterIndex(fn, val)
	if paramIdx == -1 {
		return false
	}

	// Offset if method has receiver (fn.Params[0] is receiver, method param 0 is at fn.Params[1])
	sigParams := fn.Signature.Params()
	if paramIdx >= sigParams.Len() {
		return false
	}

	paramVar := sigParams.At(paramIdx)
	paramType := paramVar.Type()

	// 2. Check if parameter type matches any registered non-nil type
	if r.matchesNonNilType(paramType) {
		return true
	}

	// 3. Check if function matches a handler rule that marks this parameter non-nil
	for _, rule := range r.handlerRules {
		if r.matchesHandlerRule(fn, rule) {
			if paramIdx < len(rule.Params) {
				return true
			}
		}
	}

	return false
}

// IsNonNilReceiver checks whether the method receiver of fn is guaranteed non-nil.
func (r *Registry) IsNonNilReceiver(fn *ssa.Function, val ssa.Value) bool {
	if fn == nil || val == nil || fn.Signature == nil || fn.Signature.Recv() == nil {
		return false
	}

	// Check if val represents the receiver
	if !r.isReceiverValue(fn, val) {
		return false
	}

	// 1. Check if fn matches any framework handler rule with receiver_non_nil: true
	for _, rule := range r.handlerRules {
		if rule.ReceiverNonNil && r.matchesHandlerRule(fn, rule) {
			return true
		}
	}

	// 2. Check if fn's package is configured under injected_receivers.packages
	if fn.Pkg != nil && fn.Pkg.Pkg != nil {
		pkgPath := fn.Pkg.Pkg.Path()
		for _, pattern := range r.injectedReceivers.Packages {
			if matchPackagePattern(pkgPath, pattern) {
				return true
			}
		}
	}

	// 3. Check if receiver type matches injected_receivers.types
	recvTypeStr := fn.Signature.Recv().Type().String()
	for _, tPattern := range r.injectedReceivers.Types {
		if normalizeTypePattern(tPattern) == normalizeTypePattern(recvTypeStr) {
			return true
		}
	}

	return false
}

// IsFrameworkHandler checks whether fn matches any registered framework handler rule.
func (r *Registry) IsFrameworkHandler(fn *ssa.Function) bool {
	if fn == nil || fn.Signature == nil {
		return false
	}
	for _, rule := range r.handlerRules {
		if r.matchesHandlerRule(fn, rule) {
			return true
		}
	}
	return false
}

func (r *Registry) resolveParameterIndex(fn *ssa.Function, val ssa.Value) int {
	offset := 0
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		offset = 1
	}

	for i, p := range fn.Params {
		if i < offset {
			continue // skip receiver
		}
		if p == val || (p.Name() != "" && val.Name() == p.Name()) {
			return i - offset
		}
	}

	return -1
}

func (r *Registry) isReceiverValue(fn *ssa.Function, val ssa.Value) bool {
	if len(fn.Params) == 0 {
		return false
	}
	// Receiver is always fn.Params[0] in Go SSA methods
	recvParam := fn.Params[0]
	if val == recvParam {
		return true
	}
	if recvParam.Name() != "" && val.Name() == recvParam.Name() {
		return true
	}
	if fn.Signature.Recv() != nil && fn.Signature.Recv().Name() != "" && val.Name() == fn.Signature.Recv().Name() {
		return true
	}
	return false
}

func (r *Registry) matchesNonNilType(t types.Type) bool {
	if t == nil {
		return false
	}

	canon := normalizeTypePattern(t.String())
	if r.nonNilTypes[canon] {
		return true
	}

	// Strip pointer and check again if pattern was value-level
	stripped := strings.TrimPrefix(canon, "*")
	if r.nonNilTypes[stripped] {
		return true
	}

	return false
}

func (r *Registry) matchesHandlerRule(fn *ssa.Function, rule HandlerRule) bool {
	if fn.Signature == nil {
		return false
	}

	params := fn.Signature.Params()
	if params.Len() != len(rule.Params) {
		return false
	}

	for i := 0; i < params.Len(); i++ {
		pType := params.At(i).Type()
		expected := normalizeTypePattern(rule.Params[i])
		actual := normalizeTypePattern(pType.String())

		if actual != expected && strings.TrimPrefix(actual, "*") != strings.TrimPrefix(expected, "*") {
			return false
		}
	}

	return true
}

func normalizeTypePattern(p string) string {
	return strings.TrimSpace(p)
}

func matchPackagePattern(pkgPath, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	if strings.HasSuffix(pattern, "/*") {
		prefix := strings.TrimSuffix(pattern, "/*")
		return pkgPath == prefix || strings.HasPrefix(pkgPath, prefix+"/")
	}
	return pkgPath == pattern
}
