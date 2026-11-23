package summary

import (
	"context"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/manu/blindspot/internal/cfg"
	"golang.org/x/tools/go/ssa"
)

func TestSummaryCache_Basic(t *testing.T) {
	cache := NewSummaryCache()
	key := ContextKey{
		FunctionID: "example.com/pkg.MyFunc",
		ArgsKey:    "0:1:-1;",
	}

	summary := &RelationalSummary{
		NonNullIfErrNil: map[int]bool{0: true},
		SliceLens:       map[int]int{1: 5},
	}

	cache.Set(key, summary)

	retrieved, found := cache.Get(key)
	if !found {
		t.Fatalf("expected cache hit for key %+v", key)
	}

	if !retrieved.NonNullIfErrNil[0] {
		t.Errorf("expected NonNullIfErrNil[0] to be true")
	}
	if retrieved.SliceLens[1] != 5 {
		t.Errorf("expected SliceLens[1] == 5, got %d", retrieved.SliceLens[1])
	}

	// Non-existent key
	_, notFound := cache.Get(ContextKey{FunctionID: "other"})
	if notFound {
		t.Errorf("expected cache miss for non-existent key")
	}
}

func TestDynamicEvaluator_Fallback(t *testing.T) {
	eval := NewDynamicEvaluator(nil, nil)

	// Test nil function
	res := eval.EvaluateCallee(context.Background(), nil, nil, nil, 0, nil)
	if res != nil {
		t.Errorf("expected nil result for nil callee")
	}

	// Test max depth cutoff
	mockFn := &ssa.Function{}
	res = eval.EvaluateCallee(context.Background(), mockFn, nil, nil, MaxInterprocDepth, nil)
	if res == nil {
		t.Fatalf("expected fallback summary on max depth")
	}

	// Test recursion callstack guard
	stack := map[*ssa.Function]bool{mockFn: true}
	res = eval.EvaluateCallee(context.Background(), mockFn, nil, nil, 0, stack)
	if res == nil {
		t.Fatalf("expected fallback summary on recursion detection")
	}
}

func TestDynamicEvaluator_EvaluatesRelationalContract(t *testing.T) {
	src := `
package testpkg

type Item struct {
	ID int
}

type MyError struct{}
func (e *MyError) Error() string { return "err" }

func GetItem(id int) (*Item, error) {
	if id <= 0 {
		return nil, &MyError{}
	}
	return &Item{ID: id}, nil
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", src, 0)
	if err != nil {
		t.Fatalf("failed to parse source: %v", err)
	}

	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Defs:  make(map[*ast.Ident]types.Object),
		Uses:  make(map[*ast.Ident]types.Object),
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("testpkg", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatalf("type check failed: %v", err)
	}

	prog := ssa.NewProgram(fset, ssa.SanityCheckFunctions)
	ssaPkg := prog.CreatePackage(pkg, []*ast.File{file}, info, true)
	ssaPkg.Build()

	getItemFn := ssaPkg.Func("GetItem")
	if getItemFn == nil {
		t.Fatalf("GetItem function not found in SSA")
	}

	eval := NewDynamicEvaluator(nil, prog)

	// Case 1: Unconstrained arguments
	summary := eval.EvaluateCallee(context.Background(), getItemFn, nil, nil, 0, nil)
	if summary == nil {
		t.Fatalf("expected summary for GetItem")
	}

	if !summary.NonNullIfErrNil[0] {
		t.Errorf("expected NonNullIfErrNil[0] == true for GetItem, got false")
	}

	// Case 2: Precondition id > 0
	callerConds := []cfg.Condition{
		{
			LHS:     "id",
			LHSType: "int",
			Op:      ">",
			RHS:     "0",
			Source:  "id > 0",
		},
	}

	summary2 := eval.EvaluateCallee(context.Background(), getItemFn, nil, callerConds, 0, nil)
	if summary2 == nil {
		t.Fatalf("expected summary for GetItem with id > 0")
	}
	if !summary2.NonNullIfErrNil[0] {
		t.Errorf("expected NonNullIfErrNil[0] == true for GetItem under id > 0")
	}
}
