package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
)

func TestConstructors_Inference(t *testing.T) {
	fixturePath := "../../testdata/fixtures/constructors_fixture.go"
	ResetStructSummaryCache()

	t.Run("DirectPointerConstructor", func(t *testing.T) {
		fn, err := cfg.LoadFunction(fixturePath, "(*SimpleService).GetName")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if !IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected SimpleService receiver to be contract protected by constructor")
		}
	})

	t.Run("InterfaceReturningConstructor_UnexportedStruct", func(t *testing.T) {
		fn, err := cfg.LoadFunction(fixturePath, "(*unexportedRepo).Find")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if !IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected unexportedRepo receiver to be contract protected by interface constructor")
		}
	})

	t.Run("MultiReturnConstructor", func(t *testing.T) {
		fn, err := cfg.LoadFunction(fixturePath, "(*ResourceComponent).IsActive")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if !IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected ResourceComponent receiver to be contract protected by multi-return constructor")
		}
	})

	t.Run("PureDTO_NoConstructor", func(t *testing.T) {
		fn, err := cfg.LoadFunction(fixturePath, "(*UserRequestDTO).Validate")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected UserRequestDTO receiver NOT to be protected (pure DTO, no constructor)")
		}

		// When analyzed by VerifyFunction, UserRequestDTO should be flagged for unshielded receiver
		paths := cfg.HarvestPaths(fn)
		result := VerifyFunction(context.Background(), fn, paths)
		if result == nil || len(result.Issues) == 0 {
			t.Errorf("expected unshielded receiver warning for UserRequestDTO.Validate, got none")
		}
	})

	t.Run("ExplicitNilGuard_RemainsNullable", func(t *testing.T) {
		fn, err := cfg.LoadFunction(fixturePath, "(*GuardedComponent).GetConfigSafe")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected GuardedComponent receiver NOT to be assumed non-nil because of explicit nil guard")
		}
	})

	t.Run("ApacheAnswer_RealRepository_AutoDiscovery", func(t *testing.T) {
		repoFile := "../../testdata/repos/answer/internal/repo/answer/answer_repo.go"
		fn, err := cfg.LoadFunction(repoFile, "(*answerRepo).GetByID")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if !IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected answerRepo receiver to be automatically recognized as non-nil via constructor/interface inference")
		}
	})

	t.Run("ApacheAnswer_RealDTO_RemainsNullable", func(t *testing.T) {
		schemaFile := "../../testdata/repos/answer/internal/schema/tag_schema.go"
		fn, err := cfg.LoadFunction(schemaFile, "Check")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
		if len(fn.Params) == 0 {
			t.Fatal("expected receiver parameter")
		}
		recvVal := fn.Params[0]
		if IsContractProtectedReceiver(fn, recvVal) {
			t.Errorf("expected GetTagInfoReq receiver NOT to be protected (it is a DTO without a constructor)")
		}
	})
}
