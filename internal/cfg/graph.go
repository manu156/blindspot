package cfg

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// BuildCFGGraph constructs a deterministic execution graph directly from Go SSA blocks and feasible paths.
// This requires NO LLM calls — it is 100% mathematically derived from compiler CFG and SMT reachability.
func BuildCFGGraph(fn *ssa.Function, paths []ExecutionPath) *MilestoneGraph {
	fset := fn.Prog.Fset

	// Map each block index to the feasible paths that traverse it
	blockPaths := make(map[int][]string)
	for _, p := range paths {
		for _, bID := range p.BlockIDs {
			blockPaths[bID] = append(blockPaths[bID], p.ID)
		}
	}

	graph := &MilestoneGraph{
		FunctionName: fn.Name(),
		Summary:      fmt.Sprintf("Deterministic compiler execution flow for %s (%d feasible paths)", fn.Name(), len(paths)),
		Milestones:   make([]Milestone, 0),
		Edges:        make([]MilestoneEdge, 0),
		Blindspots:   make([]BlindspotIssue, 0),
	}

	activeBlockSet := make(map[int]bool)
	for bID := range blockPaths {
		activeBlockSet[bID] = true
	}

	// 1. Build Milestone nodes for each active basic block
	for _, b := range fn.Blocks {
		if !activeBlockSet[b.Index] {
			continue
		}

		lineRange := computeBlockLines(b, fset)
		pIDs := blockPaths[b.Index]
		if pIDs == nil {
			pIDs = make([]string, 0)
		}
		m := Milestone{
			ID:         fmt.Sprintf("block_%d", b.Index),
			CodeLines:  lineRange,
			PathIDs:    pIDs,
			MockInput:  synthesizeMockInput(b.Index, paths),
			Blindspots: make([]BlindspotIssue, 0),
		}

		classifyBlock(b, fset, &m)
		graph.Milestones = append(graph.Milestones, m)
	}

	// 2. Build Edges connecting active blocks directly from block.Succs
	for _, b := range fn.Blocks {
		if !activeBlockSet[b.Index] || len(b.Instrs) == 0 {
			continue
		}

		fromID := fmt.Sprintf("block_%d", b.Index)
		lastInstr := b.Instrs[len(b.Instrs)-1]

		switch term := lastInstr.(type) {
		case *ssa.If:
			cond := ExtractCondition(term, fset, false)
			negCond := ExtractCondition(term, fset, true)

			// True branch (Succs[0])
			if len(b.Succs) > 0 && activeBlockSet[b.Succs[0].Index] {
				s0 := b.Succs[0]
				edgeType := "success"
				if isErrorBlock(s0) {
					edgeType = "error"
				}
				graph.Edges = append(graph.Edges, MilestoneEdge{
					From:     fromID,
					To:       fmt.Sprintf("block_%d", s0.Index),
					Label:    cond.Source,
					EdgeType: edgeType,
				})
			}

			// False branch (Succs[1])
			if len(b.Succs) > 1 && activeBlockSet[b.Succs[1].Index] {
				s1 := b.Succs[1]
				edgeType := "fallthrough"
				if isErrorBlock(s1) {
					edgeType = "error"
				}
				graph.Edges = append(graph.Edges, MilestoneEdge{
					From:     fromID,
					To:       fmt.Sprintf("block_%d", s1.Index),
					Label:    negCond.Source,
					EdgeType: edgeType,
				})
			}

		case *ssa.Jump:
			if len(b.Succs) > 0 && activeBlockSet[b.Succs[0].Index] {
				graph.Edges = append(graph.Edges, MilestoneEdge{
					From:     fromID,
					To:       fmt.Sprintf("block_%d", b.Succs[0].Index),
					EdgeType: "success",
				})
			}
		}
	}

	return MergeConsecutiveGuards(graph)
}

func classifyBlock(b *ssa.BasicBlock, fset *token.FileSet, m *Milestone) {
	if len(b.Instrs) == 0 {
		m.Type = "business_logic"
		m.Label = fmt.Sprintf("Step %d", b.Index)
		return
	}

	lastInstr := b.Instrs[len(b.Instrs)-1]

	// Check if this block returns
	if ret, ok := lastInstr.(*ssa.Return); ok {
		retVals := formatReturnValues(ret)
		hasError := false
		for _, r := range ret.Results {
			if isErrorType(r.Type()) && !isNilValue(r) {
				hasError = true
				break
			}
		}

		if hasError {
			m.Type = "error_exit"
			m.Label = fmt.Sprintf("Error Exit: return (%s)", strings.Join(retVals, ", "))
			m.FailureExit = strings.Join(retVals, ", ")
		} else {
			m.Type = "business_logic"
			m.Label = fmt.Sprintf("Return Success: (%s)", strings.Join(retVals, ", "))
		}
		return
	}

	if _, ok := lastInstr.(*ssa.Panic); ok {
		m.Type = "error_exit"
		m.Label = "Panic"
		m.FailureExit = "panic"
		return
	}

	// Check if block ends in conditional branch
	if ifInstr, ok := lastInstr.(*ssa.If); ok {
		cond := ExtractCondition(ifInstr, fset, false)
		m.ConditionsSummary = cond.Source

		// Is it a defensive guard check?
		// A guard check is a condition where one branch leads immediately to an error return
		isGuard := false
		var errorBlock *ssa.BasicBlock
		for _, succ := range b.Succs {
			if isErrorBlock(succ) {
				isGuard = true
				errorBlock = succ
				break
			}
		}

		// Find calls inside the block (e.g. validateUser, checkInventory, etc.)
		callName := findCallInBlock(b)

		if isGuard {
			m.Type = "guard"
			if callName != "" {
				m.Label = fmt.Sprintf("Guard: %s (%s)", callName, cond.Source)
			} else {
				m.Label = fmt.Sprintf("Guard: %s", cond.Source)
			}
			if errorBlock != nil {
				m.ErrorBlockID = fmt.Sprintf("block_%d", errorBlock.Index)
				errMsg := extractErrorMessage(errorBlock)
				if errMsg != "" {
					m.FailureExit = fmt.Sprintf(`return "%s"`, errMsg)
				} else {
					retVals := getBlockReturnValues(errorBlock)
					if len(retVals) > 0 {
						m.FailureExit = fmt.Sprintf("return (%s)", strings.Join(retVals, ", "))
					} else {
						m.FailureExit = "Exit on check failure"
					}
				}
			} else {
				m.FailureExit = "Exit on check failure"
			}
		} else {
			m.Type = "business_logic"
			if callName != "" {
				m.Label = fmt.Sprintf("Decision: %s (%s)", callName, cond.Source)
			} else {
				m.Label = fmt.Sprintf("Decision: %s", cond.Source)
			}
		}
		return
	}

	// Non-branching block (ends in Jump)
	callName := findCallInBlock(b)
	if callName != "" {
		m.Type = "side_effect"
		m.Label = fmt.Sprintf("Call: %s", callName)
		return
	}

	// Summarize operations
	opSummary := summarizeOperations(b)
	m.Type = "business_logic"
	if opSummary != "" {
		m.Label = opSummary
	} else {
		m.Label = fmt.Sprintf("Compute Step %d", b.Index)
	}
}

func isErrorBlock(b *ssa.BasicBlock) bool {
	if b == nil || len(b.Instrs) == 0 {
		return false
	}
	last := b.Instrs[len(b.Instrs)-1]
	if ret, ok := last.(*ssa.Return); ok {
		for _, r := range ret.Results {
			if isErrorType(r.Type()) && !isNilValue(r) {
				return true
			}
		}
		// Check for failure structs: e.g. Allowed: false or Success: false
		for _, instr := range b.Instrs {
			if store, ok := instr.(*ssa.Store); ok {
				if c, ok := store.Val.(*ssa.Const); ok && c.Value != nil && c.Value.Kind() == constant.Bool && !constant.BoolVal(c.Value) {
					if fa, ok := store.Addr.(*ssa.FieldAddr); ok {
						if st, ok := deref(fa.X.Type()).Underlying().(*types.Struct); ok && fa.Field < st.NumFields() {
							fName := strings.ToLower(st.Field(fa.Field).Name())
							if fName == "allowed" || fName == "success" || fName == "ok" || fName == "valid" {
								return true
							}
						}
					}
				}
			}
		}
	}
	if _, ok := last.(*ssa.Panic); ok {
		return true
	}
	return false
}

func extractErrorMessage(b *ssa.BasicBlock) string {
	if b == nil {
		return ""
	}
	for _, instr := range b.Instrs {
		if call, ok := instr.(*ssa.Call); ok {
			for _, arg := range call.Call.Args {
				if c, ok := arg.(*ssa.Const); ok && c.Value != nil && c.Value.Kind() == constant.String {
					str := c.Value.ExactString()
					return strings.Trim(str, `"`)
				}
			}
		}
		if store, ok := instr.(*ssa.Store); ok {
			if c, ok := store.Val.(*ssa.Const); ok && c.Value != nil && c.Value.Kind() == constant.String {
				str := c.Value.ExactString()
				return strings.Trim(str, `"`)
			}
		}
	}
	return ""
}

func getBlockReturnValues(b *ssa.BasicBlock) []string {
	if b == nil || len(b.Instrs) == 0 {
		return nil
	}
	last := b.Instrs[len(b.Instrs)-1]
	if ret, ok := last.(*ssa.Return); ok {
		return formatReturnValues(ret)
	}
	return nil
}

func isErrorType(t types.Type) bool {
	if t == nil {
		return false
	}
	if iface, ok := t.Underlying().(*types.Interface); ok {
		for i := 0; i < iface.NumMethods(); i++ {
			if iface.Method(i).Name() == "Error" {
				return true
			}
		}
	}
	return strings.Contains(t.String(), "error")
}

func isNilValue(v ssa.Value) bool {
	if v == nil {
		return true
	}
	if c, ok := v.(*ssa.Const); ok {
		return c.IsNil() || c.Value == nil
	}
	return false
}

func findCallInBlock(b *ssa.BasicBlock) string {
	for _, instr := range b.Instrs {
		if call, ok := instr.(*ssa.Call); ok {
			if callee := call.Call.StaticCallee(); callee != nil {
				return callee.Name()
			}
		}
	}
	return ""
}

func summarizeOperations(b *ssa.BasicBlock) string {
	for _, instr := range b.Instrs {
		switch v := instr.(type) {
		case *ssa.BinOp:
			return fmt.Sprintf("Calculate: %s %s %s", resolveOperandName(v.X), v.Op, resolveOperandName(v.Y))
		}
	}
	return ""
}

func computeBlockLines(b *ssa.BasicBlock, fset *token.FileSet) [2]int {
	min := 999999
	max := 0
	for _, instr := range b.Instrs {
		pos := instr.Pos()
		if !pos.IsValid() {
			if ifInstr, ok := instr.(*ssa.If); ok && ifInstr.Cond != nil {
				pos = ifInstr.Cond.Pos()
			}
		}
		if pos.IsValid() {
			l := fset.Position(pos).Line
			if l < min {
				min = l
			}
			if l > max {
				max = l
			}
		}
	}
	if max == 0 {
		// Fallback: check successors (e.g. error return block)
		for _, succ := range b.Succs {
			for _, instr := range succ.Instrs {
				if pos := instr.Pos(); pos.IsValid() {
					l := fset.Position(pos).Line
					if l > 0 {
						return [2]int{l, l}
					}
				}
			}
		}
		for _, pred := range b.Preds {
			for _, instr := range pred.Instrs {
				if pos := instr.Pos(); pos.IsValid() {
					l := fset.Position(pos).Line
					if l > 0 {
						return [2]int{l, l}
					}
				}
			}
		}
		return [2]int{0, 0}
	}
	return [2]int{min, max}
}

func synthesizeMockInput(blockIndex int, paths []ExecutionPath) map[string]any {
	mock := make(map[string]any)

	// Find the first path that visits this block and generate mock values from its conditions
	for _, p := range paths {
		visited := false
		for _, b := range p.BlockIDs {
			if b == blockIndex {
				visited = true
				break
			}
		}
		if !visited {
			continue
		}

		for _, c := range p.Conditions {
			if strings.Contains(c.LHS, "(") || strings.Contains(c.LHS, ")") || strings.Contains(c.LHS, "#") {
				continue
			}
			key := c.LHS
			if strings.Contains(key, ".") {
				parts := strings.Split(key, ".")
				key = parts[len(parts)-1]
			}
			if key == "" || strings.HasPrefix(key, "t") {
				continue
			}

			switch {
			case strings.Contains(c.LHSType, "int"):
				if c.Op == ">" || c.Op == ">=" {
					mock[key] = 1500
				} else {
					mock[key] = 250
				}
			case strings.Contains(c.LHSType, "float"):
				if c.Op == ">" || c.Op == ">=" {
					mock[key] = 1500.0
				} else {
					mock[key] = 250.0
				}
			case strings.Contains(c.LHSType, "string"):
				if c.Op == "==" {
					mock[key] = strings.Trim(c.RHS, `"`)
				} else if c.Op == "!=" {
					if c.RHS == `""` {
						mock[key] = "test-value"
					} else {
						mock[key] = "standard"
					}
				}
			case strings.Contains(c.LHSType, "bool"):
				mock[key] = (c.Op != "!=" && !c.Negated)
			}
		}

		if len(mock) > 0 {
			break
		}
	}

	return mock
}

// MergeConsecutiveGuards identifies chains of consecutive defensive guards and collapses them
// into a single "case <condition> -> error" pipeline milestone.
func MergeConsecutiveGuards(graph *MilestoneGraph) *MilestoneGraph {
	if len(graph.Milestones) == 0 {
		return graph
	}

	milestonesByID := make(map[string]*Milestone)
	for i := range graph.Milestones {
		milestonesByID[graph.Milestones[i].ID] = &graph.Milestones[i]
	}

	outEdges := make(map[string][]MilestoneEdge)
	inEdges := make(map[string][]MilestoneEdge)
	for _, e := range graph.Edges {
		outEdges[e.From] = append(outEdges[e.From], e)
		inEdges[e.To] = append(inEdges[e.To], e)
	}

	// Helper to find the pass successor of a guard
	getPassSuccessor := func(m *Milestone) (string, MilestoneEdge, bool) {
		edges := outEdges[m.ID]
		for _, e := range edges {
			if e.EdgeType != "error" {
				return e.To, e, true
			}
		}
		return "", MilestoneEdge{}, false
	}

	// Helper to find error edge of a guard
	getErrorEdge := func(m *Milestone) (MilestoneEdge, bool) {
		edges := outEdges[m.ID]
		for _, e := range edges {
			if e.EdgeType == "error" {
				return e, true
			}
		}
		return MilestoneEdge{}, false
	}

	// Find all maximal chains of length >= 2
	inChain := make(map[string]bool)
	var chains [][]*Milestone

	for i := range graph.Milestones {
		m := &graph.Milestones[i]
		if m.Type != "guard" || inChain[m.ID] {
			continue
		}

		// Check if m is the start of a chain:
		// m is start if it has no incoming pass edge from another guard
		isStart := true
		for _, inE := range inEdges[m.ID] {
			pred := milestonesByID[inE.From]
			if pred != nil && pred.Type == "guard" && inE.EdgeType != "error" {
				isStart = false
				break
			}
		}

		if !isStart {
			continue
		}

		// Build the chain starting from m
		chain := []*Milestone{m}
		curr := m
		for {
			succID, _, hasSucc := getPassSuccessor(curr)
			if !hasSucc {
				break
			}
			succ := milestonesByID[succID]
			// Next must be a guard, must only have curr as its incoming edge (no join)
			if succ == nil || succ.Type != "guard" || len(inEdges[succID]) != 1 {
				break
			}
			chain = append(chain, succ)
			curr = succ
		}

		if len(chain) >= 2 {
			for _, item := range chain {
				inChain[item.ID] = true
			}
			chains = append(chains, chain)
		}
	}

	if len(chains) == 0 {
		return graph
	}

	absorbedNodes := make(map[string]bool)
	var newPipelines []Milestone

	// Map to track chain replacement
	chainStartToPipeline := make(map[string]string)
	chainEndToPassEdge := make(map[string]MilestoneEdge)

	for _, chain := range chains {
		startID := chain[0].ID
		endID := chain[len(chain)-1].ID
		pipelineID := fmt.Sprintf("pipeline_%s_%s", startID, endID)
		chainStartToPipeline[startID] = pipelineID

		_, lastPassEdge, _ := getPassSuccessor(chain[len(chain)-1])
		chainEndToPassEdge[endID] = lastPassEdge

		// Collect guard check steps
		var steps []GuardCheckStep
		var allPathIDs []string
		mergedMock := make(map[string]any)
		minLine := chain[0].CodeLines[0]
		maxLine := chain[0].CodeLines[1]

		for _, g := range chain {
			absorbedNodes[g.ID] = true
			if g.ErrorBlockID != "" {
				absorbedNodes[g.ErrorBlockID] = true
			}

			// Find error condition
			cond := g.ConditionsSummary
			if errEdge, hasErr := getErrorEdge(g); hasErr && errEdge.Label != "" {
				cond = errEdge.Label
			}
			if cond == "" {
				cond = g.Label
			}

			steps = append(steps, GuardCheckStep{
				ID:          g.ID,
				Condition:   cond,
				FailureExit: g.FailureExit,
				CodeLines:   g.CodeLines,
			})

			allPathIDs = append(allPathIDs, g.PathIDs...)
			if g.CodeLines[0] > 0 && (minLine == 0 || g.CodeLines[0] < minLine) {
				minLine = g.CodeLines[0]
			}
			if g.CodeLines[1] > maxLine {
				maxLine = g.CodeLines[1]
			}

			if mockMap, ok := g.MockInput.(map[string]any); ok {
				for k, v := range mockMap {
					mergedMock[k] = v
				}
			}
		}

		pipelineMilestone := Milestone{
			ID:                pipelineID,
			Label:             fmt.Sprintf("Validation & Guard Pipeline (%d checks)", len(chain)),
			Type:              "guard_pipeline",
			GuardSteps:        steps,
			CodeLines:         [2]int{minLine, maxLine},
			PathIDs:           uniqueStrings(allPathIDs),
			MockInput:         mergedMock,
			ConditionsSummary: fmt.Sprintf("%d consecutive defensive checks passed", len(chain)),
		}
		newPipelines = append(newPipelines, pipelineMilestone)
	}

	// Also find error exit blocks targeted by absorbed error edges
	for _, e := range graph.Edges {
		if inChain[e.From] && e.EdgeType == "error" {
			absorbedNodes[e.To] = true
		}
	}

	// Build new milestone list
	newGraph := &MilestoneGraph{
		FunctionName: graph.FunctionName,
		Summary:      graph.Summary,
		Milestones:   make([]Milestone, 0),
		Edges:        make([]MilestoneEdge, 0),
		Blindspots:   make([]BlindspotIssue, 0),
	}

	// Add pipeline nodes first
	newGraph.Milestones = append(newGraph.Milestones, newPipelines...)

	for _, m := range graph.Milestones {
		if !absorbedNodes[m.ID] {
			newGraph.Milestones = append(newGraph.Milestones, m)
		}
	}

	// Rebuild edges
	for _, e := range graph.Edges {
		// If edge originated from a chain member
		if inChain[e.From] {
			// If it is the last node's pass edge, redirect from pipelineID
			if passEdge, ok := chainEndToPassEdge[e.From]; ok && e.To == passEdge.To && e.EdgeType != "error" {
				var pID string
				for _, chain := range chains {
					if chain[len(chain)-1].ID == e.From {
						pID = fmt.Sprintf("pipeline_%s_%s", chain[0].ID, chain[len(chain)-1].ID)
						break
					}
				}
				if pID != "" {
					newGraph.Edges = append(newGraph.Edges, MilestoneEdge{
						From:     pID,
						To:       e.To,
						Label:    "All Checks Pass",
						EdgeType: "success",
					})
				}
			}
			// Skip all other internal edges of the chain
			continue
		}

		// If edge targeted a chain start
		if pID, ok := chainStartToPipeline[e.To]; ok {
			newGraph.Edges = append(newGraph.Edges, MilestoneEdge{
				From:     e.From,
				To:       pID,
				Label:    e.Label,
				EdgeType: e.EdgeType,
			})
			continue
		}

		// Skip edges pointing to absorbed error blocks
		if absorbedNodes[e.To] {
			continue
		}

		// Normal edge
		newGraph.Edges = append(newGraph.Edges, e)
	}

	if newGraph.Milestones == nil {
		newGraph.Milestones = make([]Milestone, 0)
	}
	if newGraph.Edges == nil {
		newGraph.Edges = make([]MilestoneEdge, 0)
	}
	if newGraph.Blindspots == nil {
		newGraph.Blindspots = make([]BlindspotIssue, 0)
	}

	return newGraph
}

func uniqueStrings(slice []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, s := range slice {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// InjectBlindspots links verified and potential blindspot issues into the graph.
// Formally proven issues generate dedicated "blindspot_ghost" nodes on the canvas.
// Potential/unsure issues are attached directly to their parent milestones (collapsed by default in UI).
func InjectBlindspots(graph *MilestoneGraph, issues []BlindspotIssue) {
	if graph == nil {
		return
	}
	if issues == nil {
		issues = make([]BlindspotIssue, 0)
	}

	graph.Blindspots = issues
	if len(issues) == 0 {
		return
	}

	for _, issue := range issues {
		// Find closest matching milestone
		var targetIdx = -1
		for i, m := range graph.Milestones {
			if m.Type == "blindspot_ghost" {
				continue
			}
			if issue.Line >= m.CodeLines[0] && issue.Line <= m.CodeLines[1] {
				targetIdx = i
				break
			}
		}

		// Fallback: match by preceding line or first milestone
		if targetIdx == -1 {
			for i, m := range graph.Milestones {
				if m.Type == "blindspot_ghost" {
					continue
				}
				if m.CodeLines[0] <= issue.Line {
					targetIdx = i
				}
			}
		}
		if targetIdx == -1 && len(graph.Milestones) > 0 {
			targetIdx = 0
		}

		if targetIdx >= 0 {
			targetM := &graph.Milestones[targetIdx]
			targetM.Blindspots = append(targetM.Blindspots, issue)

			// For formally proven issues (Tier 1): generate a dedicated ghost node on canvas
			if issue.Confidence == ConfidenceProven {
				ghostID := fmt.Sprintf("ghost_%s", issue.ID)
				pIDs := issue.PathIDs
				if pIDs == nil {
					pIDs = make([]string, 0)
				}
				mockInput := issue.MockPayload
				if mockInput == nil {
					mockInput = make(map[string]any)
				}
				ghostNode := Milestone{
					ID:          ghostID,
					Label:       issue.Title,
					Type:        "blindspot_ghost",
					CodeLines:   [2]int{issue.Line, issue.Line},
					FailureExit: issue.Description,
					MockInput:   mockInput,
					PathIDs:     pIDs,
					Blindspots:  []BlindspotIssue{issue},
				}
				graph.Milestones = append(graph.Milestones, ghostNode)
				graph.Edges = append(graph.Edges, MilestoneEdge{
					From:     targetM.ID,
					To:       ghostID,
					Label:    "⚠️ unhandled",
					EdgeType: "ghost",
				})
			}
		}
	}
}
