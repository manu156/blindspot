package cfg

import (
	"fmt"
	"go/token"

	"golang.org/x/tools/go/ssa"
)

const (
	maxLoopVisits       = 1   // k=1 loop bound (MVP scope)
	maxPathsPerFunction = 128 // Path explosion safeguard to prevent OOM on large functions
)

// HarvestPaths performs a DFS from the entry block, collecting all root-to-leaf paths.
func HarvestPaths(fn *ssa.Function) []ExecutionPath {
	if fn == nil || len(fn.Blocks) == 0 {
		return make([]ExecutionPath, 0)
	}

	paths := make([]ExecutionPath, 0)
	fset := fn.Prog.Fset

	type frame struct {
		block      *ssa.BasicBlock
		conditions []Condition
		visited    map[int]int // block index → visit count
		blockIDs   []int
	}

	stack := []frame{{
		block:      fn.Blocks[0],
		conditions: make([]Condition, 0),
		visited:    map[int]int{},
		blockIDs:   make([]int, 0),
	}}

	pathCounter := 0

	for len(stack) > 0 {
		if len(paths) >= maxPathsPerFunction {
			break
		}

		if len(stack) > 2048 {
			stack = stack[len(stack)-1024:]
		}

		// Pop
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		block := f.block

		// Loop bounding
		if f.visited[block.Index] >= maxLoopVisits {
			continue
		}

		// Clone visited map
		newVisited := make(map[int]int, len(f.visited)+1)
		for k, v := range f.visited {
			newVisited[k] = v
		}
		newVisited[block.Index]++

		newBlockIDs := append(append([]int{}, f.blockIDs...), block.Index)

		if len(block.Instrs) == 0 {
			continue
		}

		lastInstr := block.Instrs[len(block.Instrs)-1]

		switch term := lastInstr.(type) {
		case *ssa.Return:
			pathCounter++
			paths = append(paths, ExecutionPath{
				ID:           fmt.Sprintf("path_%d", pathCounter),
				Conditions:   cloneConditions(f.conditions),
				Terminal:     "return",
				ReturnValues: formatReturnValues(term),
				BlockIDs:     newBlockIDs,
				LineRange:    computeLineRange(fn, newBlockIDs, fset),
			})

		case *ssa.Panic:
			pathCounter++
			paths = append(paths, ExecutionPath{
				ID:           fmt.Sprintf("path_%d", pathCounter),
				Conditions:   cloneConditions(f.conditions),
				Terminal:     "panic",
				ReturnValues: make([]string, 0),
				BlockIDs:     newBlockIDs,
				LineRange:    computeLineRange(fn, newBlockIDs, fset),
			})

		case *ssa.If:
			ifInstr := term
			cond := ExtractCondition(ifInstr, fset, false)
			negCond := ExtractCondition(ifInstr, fset, true)

			// Then branch (Succs[0] = true)
			thenConds := append(cloneConditions(f.conditions), cond)
			stack = append(stack, frame{
				block:      block.Succs[0],
				conditions: thenConds,
				visited:    copyVisited(newVisited),
				blockIDs:   newBlockIDs,
			})

			// Else branch (Succs[1] = false)
			elseConds := append(cloneConditions(f.conditions), negCond)
			stack = append(stack, frame{
				block:      block.Succs[1],
				conditions: elseConds,
				visited:    copyVisited(newVisited),
				blockIDs:   newBlockIDs,
			})

		case *ssa.Jump:
			stack = append(stack, frame{
				block:      block.Succs[0],
				conditions: f.conditions,
				visited:    newVisited,
				blockIDs:   newBlockIDs,
			})
		}
	}

	return paths
}

func cloneConditions(conds []Condition) []Condition {
	if conds == nil {
		return make([]Condition, 0)
	}
	cloned := make([]Condition, len(conds))
	copy(cloned, conds)
	return cloned
}

func copyVisited(m map[int]int) map[int]int {
	newMap := make(map[int]int, len(m))
	for k, v := range m {
		newMap[k] = v
	}
	return newMap
}

func formatReturnValues(ret *ssa.Return) []string {
	vals := make([]string, 0, len(ret.Results))
	for _, r := range ret.Results {
		vals = append(vals, resolveOperandName(r))
	}
	return vals
}

func computeLineRange(fn *ssa.Function, blockIDs []int, fset *token.FileSet) [2]int {
	minLine := int(^uint(0) >> 1) // MaxInt
	maxLine := 0

	for _, idx := range blockIDs {
		if idx >= len(fn.Blocks) {
			continue
		}
		block := fn.Blocks[idx]
		for _, instr := range block.Instrs {
			if pos := instr.Pos(); pos.IsValid() {
				line := fset.Position(pos).Line
				if line < minLine {
					minLine = line
				}
				if line > maxLine {
					maxLine = line
				}
			}
		}
	}

	if maxLine == 0 {
		return [2]int{0, 0}
	}
	return [2]int{minLine, maxLine}
}
