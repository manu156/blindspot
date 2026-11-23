package verifier

import (
	"context"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

func TestStoreForwarding_SafeLocalAllocClosure(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "SafeLocalAllocClosure")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) != 0 {
		t.Fatalf("expected 0 nil dereference issues for SafeLocalAllocClosure, got %d: %+v", len(issues), issues)
	}
}

func TestStoreForwarding_BadReassignNil(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadReassignNil")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected nil dereference issue when req is reassigned to nil, got 0")
	}

	found := false
	for _, issue := range issues {
		if issue.Type == "nil_dereference" && issue.Target == "req" {
			found = true
			t.Logf("Successfully detected reaching nil on path: %s at L%d", issue.Title, issue.Line)
		}
	}
	if !found {
		t.Fatalf("expected nil_dereference on req, got: %+v", issues)
	}
}

func TestStoreForwarding_BadReassignNilWithClosure(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadReassignNilWithClosure")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected nil dereference issue when cell is reassigned to nil, got 0")
	}

	found := false
	for _, issue := range issues {
		if issue.Type == "nil_dereference" && issue.Target == "req" {
			found = true
			t.Logf("Successfully detected reaching nil in storage cell on path: %s at L%d", issue.Title, issue.Line)
		}
	}
	if !found {
		t.Fatalf("expected nil_dereference on req, got: %+v", issues)
	}
}

func TestStoreForwarding_BadUninitialized(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadUninitialized")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected nil dereference issue for uninitialized variable, got 0")
	}

	found := false
	for _, issue := range issues {
		if issue.Type == "nil_dereference" && issue.Target == "req" {
			found = true
			t.Logf("Successfully detected uninitialized pointer: %s at L%d", issue.Title, issue.Line)
		}
	}
	if !found {
		t.Fatalf("expected nil_dereference on req, got: %+v", issues)
	}
}

func TestStoreForwarding_BadEscapedAddress(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadEscapedAddress")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected nil dereference issue for escaped address variable, got 0")
	}

	found := false
	for _, issue := range issues {
		if issue.Type == "nil_dereference" && issue.Target == "req" {
			found = true
			t.Logf("Successfully detected unshielded escaped pointer: %s at L%d", issue.Title, issue.Line)
		}
	}
	if !found {
		t.Fatalf("expected nil_dereference on req, got: %+v", issues)
	}
}

func TestDirectObjectAllocVsCell(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "SafeLocalAllocClosure")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	var foundDirectAlloc, foundCellAlloc bool
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if alloc, ok := instr.(*ssa.Alloc); ok {
				if isDirectObjectAlloc(alloc) {
					foundDirectAlloc = true
					t.Logf("Found direct object alloc: %v (type %v)", alloc, alloc.Type())
				} else {
					foundCellAlloc = true
					t.Logf("Found storage cell alloc: %v (type %v)", alloc, alloc.Type())
				}
			}
		}
	}

	if !foundDirectAlloc {
		t.Errorf("expected to find at least one direct object alloc (*UserReq)")
	}
	if !foundCellAlloc {
		t.Errorf("expected to find at least one variable cell alloc (**UserReq)")
	}
}

func TestStoreForwarding_AnswerGetUnreviewedPostPage(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/review_controller.go", "(*ReviewController).GetUnreviewedPostPage")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/review_controller.go", "GetUnreviewedPostPage")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	if len(paths) == 0 {
		t.Fatal("expected paths")
	}

	issues := checkNilDereferences(context.Background(), fn, paths)
	for _, issue := range issues {
		if issue.Line == 72 && (issue.Target == "req" || issue.Target == "req.UserID") {
			t.Fatalf("regression: GetUnreviewedPostPage L72 was flagged as nil dereference: %+v", issue)
		}
	}
	t.Logf("GetUnreviewedPostPage verified safe at L72! Issues found in function: %d", len(issues))
}

func TestEmbeddedStruct_SafeValueEmbed(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "SafeValueEmbed")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) != 0 {
		t.Fatalf("expected 0 issues for SafeValueEmbed, got %d: %+v", len(issues), issues)
	}
}

func TestEmbeddedStruct_BadPointerEmbed(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/fixtures/store_forwarding.go", "BadPointerEmbed")
	if err != nil {
		t.Fatalf("failed to load function: %v", err)
	}

	paths := cfg.HarvestPaths(fn)
	issues := checkNilDereferences(context.Background(), fn, paths)
	if len(issues) == 0 {
		t.Fatalf("expected nil dereference issue for BadPointerEmbed, got 0")
	}
	t.Logf("BadPointerEmbed correctly caught defect: %+v", issues[0])
}

func TestEmbeddedStruct_AnswerAddQuestion(t *testing.T) {
	fn, err := cfg.LoadFunction("../../testdata/repos/answer/internal/controller/question_controller.go", "(*QuestionController).AddQuestion")
	if err != nil {
		fn, err = cfg.LoadFunction("../../testdata/repos/answer/internal/controller/question_controller.go", "AddQuestion")
		if err != nil {
			t.Fatalf("failed to load function: %v", err)
		}
	}

	paths := cfg.HarvestPaths(fn)
	issues := checkNilDereferences(context.Background(), fn, paths)
	for _, issue := range issues {
		if issue.Line == 453 {
			t.Fatalf("regression: AddQuestion L453 flagged as nil dereference: %+v", issue)
		}
	}
	t.Logf("AddQuestion L453 verified safe (no false positive)! Total nil issues in func: %d", len(issues))
}
