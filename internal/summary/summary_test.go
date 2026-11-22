package summary

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

func TestSummaryExtraction(t *testing.T) {
	rankFile := filepath.Join("..", "..", "testdata", "repos", "answer", "internal", "service", "rank", "rank_service.go")
	fn, err := cfg.LoadFunction(rankFile, "CheckOperationPermissions")
	if err != nil {
		t.Fatalf("failed to load CheckOperationPermissions: %v", err)
	}

	reg := BuildProjectSummaries(fn.Prog)
	summary := reg.Get(fn)
	if summary == nil {
		t.Fatalf("summary for CheckOperationPermissions not found in registry")
	}

	// Verify that return 0 has length matching param 2 (actions []string)
	paramIdx, ok := summary.SliceLenFromParam[0]
	if !ok {
		t.Errorf("expected SliceLenFromParam[0] to be present, got %+v", summary.SliceLenFromParam)
	} else if paramIdx != 2 {
		t.Errorf("expected SliceLenFromParam[0] == 2 (actions), got %d", paramIdx)
	}
}

func TestResolveCallerSliceLen(t *testing.T) {
	answerDir := filepath.Join("..", "..", "testdata", "repos", "answer")
	manifest, prog, fnMap, err := cfg.LoadProject(answerDir)
	if err != nil {
		t.Fatalf("failed to load project: %v", err)
	}
	_ = manifest

	var fn *ssa.Function
	for k, v := range fnMap {
		if strings.Contains(k, "Comment") {
			t.Logf("fnMap key: %s", k)
			if strings.Contains(k, "AddComment") {
				t.Logf("  candidate: %s, pkg=%v", v.String(), v.Pkg)
			}
		}
		if strings.Contains(v.String(), "CommentController") && strings.Contains(v.String(), "AddComment") {
			fn = v
		}
	}
	if fn == nil {
		t.Fatalf("CommentController.AddComment not found in fnMap")
	}
	t.Logf("Found fn: %s, blocks=%d", fn, len(fn.Blocks))

	reg := BuildProjectSummaries(prog)

	// Find the IndexAddr instruction in AddComment (canList[3])
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if idxAddr, ok := instr.(*ssa.IndexAddr); ok {
				knownLen, ok := reg.ResolveKnownSliceLen(fn, idxAddr.X)
				t.Logf("idxAddr: %s, X=%s (%T), knownLen=%d, ok=%v", idxAddr, idxAddr.X, idxAddr.X, knownLen, ok)
				if ok && knownLen == 4 {
					// Proven!
					t.Logf("Successfully resolved known slice length: %d for %s", knownLen, idxAddr.X)
					return
				}
			}
		}
	}

	t.Errorf("failed to resolve known slice length 4 for canList in AddComment")
}
