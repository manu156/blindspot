package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/contracts"
)

func TestVerifyAccountCheckout(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/blindspot_cases.go", "ProcessAccountCheckout")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Proven == 0 {
		t.Errorf("expected proven blindspots, got 0")
	}
}

func TestVerifyK8sCVE(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/k8s_cve_2024_0793.go", "ComputeStabilizationWindow")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Proven != 2 {
		t.Fatalf("expected 2 proven blindspots (CVE-2024-0793), got %d", result.Proven)
	}
	if result.Issues[0].Target != "spec.Behavior.ScaleUp" || result.Issues[1].Target != "spec.Behavior.ScaleDown" {
		t.Fatalf("unexpected blindspot targets: %+v, %+v", result.Issues[0].Target, result.Issues[1].Target)
	}
}

func TestVerifyDockerIPAMLeak(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/docker_ipam_leak.go", "CreateContainerEndpoint")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Proven != 1 {
		t.Fatalf("expected 1 proven rollback leak, got %d", result.Proven)
	}
	if result.Issues[0].Type != "rollback_leak" || result.Issues[0].Target != "allocateIP" {
		t.Fatalf("unexpected issue: %+v", result.Issues[0])
	}
}

func TestVerifyHelmUncheckedError(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/helm_validator_unchecked_err.go", "DeployChartRelease")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	hasUncheckedErr := false
	for _, issue := range result.Issues {
		if issue.Type == "unchecked_error" && issue.Target == "auditSecurityEvent" {
			hasUncheckedErr = true
			break
		}
	}
	if !hasUncheckedErr {
		t.Fatalf("expected unchecked_error issue for auditSecurityEvent")
	}
}

func TestVerifyMinIOFallthrough(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/minio_cve_fallthrough.go", "ValidateUploadRequest")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	controlLines := getControlStatementLines(fn)
	t.Logf("MinIO control lines: %v", controlLines)

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Found %d blindspots (%d proven, %d potential)", result.Total, result.Proven, result.Potential)
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s", issue.Confidence, issue.Severity, issue.Line, issue.Title)
	}

	if result.Potential != 1 {
		t.Fatalf("expected 1 potential fallthrough issue, got %d", result.Potential)
	}
	if result.Issues[0].Type != "silent_fallthrough" {
		t.Fatalf("unexpected issue type: %s", result.Issues[0].Type)
	}
	if result.Issues[0].Subtype != FallthroughSubtypeOmittedCase {
		t.Fatalf("expected subtype %s, got %s", FallthroughSubtypeOmittedCase, result.Issues[0].Subtype)
	}
	if result.Issues[0].Severity != SeverityWarning {
		t.Fatalf("expected severity %s, got %s", SeverityWarning, result.Issues[0].Severity)
	}
}

func TestFallthroughSubtypes(t *testing.T) {
	// 1. Test Error Swallow
	fnErr, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateErrorSwallow")
	if err != nil {
		t.Fatalf("failed to load DemonstrateErrorSwallow: %v", err)
	}
	resErr := VerifyFunction(context.Background(), fnErr, cfg.HarvestPaths(fnErr))
	if len(resErr.Issues) != 1 {
		t.Fatalf("expected 1 issue for DemonstrateErrorSwallow, got %d", len(resErr.Issues))
	}
	if resErr.Issues[0].Subtype != FallthroughSubtypeErrorSwallow {
		t.Fatalf("expected subtype %s, got %s", FallthroughSubtypeErrorSwallow, resErr.Issues[0].Subtype)
	}
	if resErr.Issues[0].Severity != SeverityWarning {
		t.Fatalf("expected severity %s, got %s", SeverityWarning, resErr.Issues[0].Severity)
	}

	// 2. Test Switch Omitted Case
	fnSwitch, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateSwitchOmittedCase")
	if err != nil {
		t.Fatalf("failed to load DemonstrateSwitchOmittedCase: %v", err)
	}
	resSwitch := VerifyFunction(context.Background(), fnSwitch, cfg.HarvestPaths(fnSwitch))
	if len(resSwitch.Issues) != 1 {
		t.Fatalf("expected 1 issue for DemonstrateSwitchOmittedCase, got %d", len(resSwitch.Issues))
	}
	if resSwitch.Issues[0].Subtype != FallthroughSubtypeOmittedCase {
		t.Fatalf("expected subtype %s, got %s", FallthroughSubtypeOmittedCase, resSwitch.Issues[0].Subtype)
	}
	if resSwitch.Issues[0].Severity != SeverityWarning {
		t.Fatalf("expected severity %s, got %s", SeverityWarning, resSwitch.Issues[0].Severity)
	}

	// 3. Test Domain Flow Split
	fnDomain, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateDomainFlowSplit")
	if err != nil {
		t.Fatalf("failed to load DemonstrateDomainFlowSplit: %v", err)
	}
	resDomain := VerifyFunction(context.Background(), fnDomain, cfg.HarvestPaths(fnDomain))
	if len(resDomain.Issues) != 1 {
		t.Fatalf("expected 1 issue for DemonstrateDomainFlowSplit, got %d", len(resDomain.Issues))
	}
	if resDomain.Issues[0].Subtype != FallthroughSubtypeFlowSplit {
		t.Fatalf("expected subtype %s, got %s", FallthroughSubtypeFlowSplit, resDomain.Issues[0].Subtype)
	}
	if resDomain.Issues[0].Severity != SeverityInfo {
		t.Fatalf("expected severity %s, got %s", SeverityInfo, resDomain.Issues[0].Severity)
	}
}

func TestFallthroughDeclarativeSuppression(t *testing.T) {
	origReg := contracts.GetActiveRegistry()
	defer contracts.SetActiveRegistry(origReg)

	fnDomain, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateDomainFlowSplit")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}
	fnErr, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DemonstrateErrorSwallow")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	// Case 1: Suppress domain flow splits via report_domain_flow_splits: false
	reg := contracts.NewRegistry()
	reportFlow := false
	reg.SetAnalysisConfig(contracts.AnalysisConfig{
		LogicGaps: contracts.LogicGapsConfig{
			ReportDomainFlowSplits: &reportFlow,
		},
	})
	contracts.SetActiveRegistry(reg)

	resDomain := VerifyFunction(context.Background(), fnDomain, cfg.HarvestPaths(fnDomain))
	if len(resDomain.Issues) != 0 {
		t.Fatalf("expected domain flow split to be suppressed when report_domain_flow_splits=false, got %d issues", len(resDomain.Issues))
	}
	// Error swallow must NOT be suppressed
	resErr := VerifyFunction(context.Background(), fnErr, cfg.HarvestPaths(fnErr))
	if len(resErr.Issues) != 1 {
		t.Fatalf("expected error swallow to remain reported, got %d", len(resErr.Issues))
	}

	// Case 2: Explicit suppression rule for DemonstrateDomainFlowSplit
	reg2 := contracts.NewRegistry()
	reportFlowTrue := true
	reg2.SetAnalysisConfig(contracts.AnalysisConfig{
		LogicGaps: contracts.LogicGapsConfig{
			ReportDomainFlowSplits: &reportFlowTrue,
			Suppress: []contracts.SuppressionRule{
				{
					EntryPoint: "DemonstrateDomainFlowSplit",
					Reason:     "Intentional base pagination formatting",
				},
			},
		},
	})
	contracts.SetActiveRegistry(reg2)

	resDomain2 := VerifyFunction(context.Background(), fnDomain, cfg.HarvestPaths(fnDomain))
	if len(resDomain2.Issues) != 0 {
		t.Fatalf("expected DemonstrateDomainFlowSplit to be suppressed by rule, got %d issues", len(resDomain2.Issues))
	}
}

func TestVerifyBooleanShortCircuitNotFallthrough(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "EvaluatePermission")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	for _, issue := range result.Issues {
		if issue.Type == "silent_fallthrough" {
			t.Fatalf("unexpected silent_fallthrough issue on pure boolean expression: %s", issue.Title)
		}
	}
	if result.Potential != 0 {
		t.Fatalf("expected 0 potential issues, got %d", result.Potential)
	}
}

func TestVerifySliceBounds(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "ProcessBatchTasks")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Slice bounds found %d issues", len(result.Issues))
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s (%s)", issue.Confidence, issue.Severity, issue.Line, issue.Title, issue.Type)
	}

	found := false
	for _, issue := range result.Issues {
		if issue.Type == "bounds_out_of_range" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected bounds_out_of_range issue")
	}
}

func TestVerifyTypeAssertion(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "DispatchEvent")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Type assert found %d issues", len(result.Issues))
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s (%s)", issue.Confidence, issue.Severity, issue.Line, issue.Title, issue.Type)
	}

	found := false
	for _, issue := range result.Issues {
		if issue.Type == "unsafe_type_assertion" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected unsafe_type_assertion issue")
	}
}

func TestVerifyNilMapUpdate(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "RecordMetrics")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Nil map found %d issues", len(result.Issues))
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s (%s)", issue.Confidence, issue.Severity, issue.Line, issue.Title, issue.Type)
	}

	found := false
	for _, issue := range result.Issues {
		if issue.Type == "nil_map_write" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected nil_map_write issue")
	}
}

func TestVerifyContextLeak(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/candidate_defects.go", "FetchWithTimeout")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected verification result")
	}

	t.Logf("Context leak found %d issues", len(result.Issues))
	for _, issue := range result.Issues {
		t.Logf("  [%s][%s] L%d: %s (%s)", issue.Confidence, issue.Severity, issue.Line, issue.Title, issue.Type)
	}

	found := false
	for _, issue := range result.Issues {
		if issue.Type == "context_leak" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected context_leak issue")
	}
}

func TestFrameworkContractsAndConstructors(t *testing.T) {
	_, _, fnMap, err := cfg.LoadProject("../../testdata/fixtures")
	if err != nil {
		t.Fatalf("failed to load project: %v", err)
	}

	for name, fn := range fnMap {
		contract := ResolveFunctionContract(fn)
		if contract != nil {
			t.Logf("Function %s has contract %s (nonNullRecv=%v)", name, contract.Name, contract.NonNullReceiver)
		}
	}
}

func TestDefectClassificationDimensions(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/blindspot_cases.go", "ProcessAccountCheckout")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil || len(result.Issues) == 0 {
		t.Fatal("expected issues with dimensions")
	}

	for _, issue := range result.Issues {
		if issue.Category == "" {
			t.Errorf("issue %s has empty category", issue.ID)
		}
		if issue.Severity == "" {
			t.Errorf("issue %s has empty severity", issue.ID)
		}
		if issue.Confidence == "" {
			t.Errorf("issue %s has empty confidence", issue.ID)
		}
		if issue.Exposure == "" {
			t.Errorf("issue %s has empty exposure", issue.ID)
		}
		t.Logf("Issue %s: category=%s type=%s severity=%s confidence=%s exposure=%s",
			issue.ID, issue.Category, issue.Type, issue.Severity, issue.Confidence, issue.Exposure)
	}
}

func TestExposureResolution(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/schema/tag_schema.go", "Check")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	result := VerifyFunction(context.Background(), fn, paths)
	if result == nil {
		t.Fatal("expected result")
	}

	if result.UnshieldedAPI == 0 {
		t.Errorf("expected at least 1 unshielded_api issue, got %d", result.UnshieldedAPI)
	}
	for _, issue := range result.Issues {
		if issue.Exposure != ExposureUnshieldedAPI {
			t.Errorf("expected ExposureUnshieldedAPI, got %s", issue.Exposure)
		}
		if issue.Category != CategoryCrash {
			t.Errorf("expected CategoryCrash, got %s", issue.Category)
		}
		if issue.ExposureReason == "" {
			t.Errorf("expected non-empty ExposureReason")
		}
		t.Logf("Verified Unshielded API issue: %s, reason=%s", issue.Title, issue.ExposureReason)
	}
}

