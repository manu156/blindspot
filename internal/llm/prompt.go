package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/manu/blindspot/internal/cfg"
)

const systemPrompt = `You are a formal code comprehension engine. You receive the raw execution paths of a Go function extracted via compiler SSA analysis.

Your goal is to synthesize an accurate, formally verified Control Flow Graph (CFG) of business milestones and execution flow.

CRITICAL GRAPH TOPOLOGY RULES:

1. PARALLEL BRANCHES (Fork & Join / Diamond Flow):
   When code contains branching decisions (e.g. 'if req.Tier == "VIP" { ... } else { ... }'):
   - These branches are MUTUALLY EXCLUSIVE alternative paths.
   - You MUST create distinct parallel milestone nodes for each alternative:
     * Node 1: e.g. "Apply VIP Tier Discount" (for paths where Tier == "VIP")
     * Node 2: e.g. "Apply Promo Code / Standard Pricing" (for paths where Tier != "VIP")
   - Both parallel nodes MUST have the SAME PARENT node (the step immediately preceding the branch).
   - Both parallel nodes MUST connect to the SAME CHILD node (the downstream step where execution merges, e.g. "Process Payment").
   - NEVER chain mutually exclusive branches in a straight line! VIP users do not run promo code checks.

2. GUARD SEQUENCES & ERROR EXITS:
   - Consecutive input/precondition guards that must all pass in series should flow sequentially (Step 1 -> Step 2 -> Step 3).
   - When a guard check fails, connect an edge to "error_exit" with edge_type="error" and a descriptive label (e.g. "Missing User ID").
   - NEVER create self-loops (e.g., from: "step_1", to: "step_1" is strictly forbidden).

3. ACCURATE PATH MAPPING:
   - For each milestone, "path_ids" MUST only list the paths that actually execute through that milestone.
   - Mutually exclusive branches must NEVER share the same path IDs.

4. MOCK INPUT FIXTURES:
   - Generate realistic mock_input JSON for each milestone that satisfies the accumulated preconditions of that branch.

Respond ONLY with valid JSON matching this schema (no markdown formatting, no code fences):
{
  "function_name": "string",
  "summary": "one-sentence summary of business intent",
  "milestones": [
    {
      "id": "step_1",
      "label": "Human-readable milestone name",
      "type": "guard | business_logic | error_exit | side_effect",
      "failure_exit": "what happens on failure (e.g. '400 Bad Request')",
      "conditions_summary": "human-readable summary of preconditions",
      "mock_input": { ... },
      "code_lines": [startLine, endLine],
      "path_ids": ["path_1", "path_2"]
    }
  ],
  "edges": [
    {
      "from": "step_X",
      "to": "step_Y or error_exit",
      "label": "edge condition or outcome label",
      "edge_type": "success | error | fallthrough"
    }
  ]
}`

const userPromptTemplate = `Analyze the following %d execution paths for Go function "%s" and construct the MilestoneGraph:

%s

Remember:
- Branching decisions (if/else) MUST branch into parallel nodes with the SAME PARENT and converge into the SAME CHILD.
- Error bailouts MUST point to "error_exit" with edge_type="error". Never emit self-loops.`

// ClusterPaths sends execution paths to the LLM for semantic clustering.
func ClusterPaths(ctx context.Context, client *Client, funcName string, paths []cfg.ExecutionPath) (*MilestoneGraph, error) {
	pathsJSON, err := json.MarshalIndent(paths, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to serialize paths: %w", err)
	}

	userPrompt := fmt.Sprintf(userPromptTemplate, len(paths), funcName, string(pathsJSON))

	response, err := client.Complete(ctx, systemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("LLM request failed: %w", err)
	}

	response = extractJSON(response)

	var graph MilestoneGraph
	if err := json.Unmarshal([]byte(response), &graph); err != nil {
		return nil, fmt.Errorf("failed to parse LLM response as MilestoneGraph: %w\nRaw response:\n%s", err, response)
	}

	return &graph, nil
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, "```json"); idx != -1 {
		s = s[idx+len("```json"):]
		if endIdx := strings.LastIndex(s, "```"); endIdx != -1 {
			s = s[:endIdx]
		}
	} else if idx := strings.Index(s, "```"); idx != -1 {
		s = s[idx+len("```"):]
		if endIdx := strings.LastIndex(s, "```"); endIdx != -1 {
			s = s[:endIdx]
		}
	} else {
		first := strings.Index(s, "{")
		last := strings.LastIndex(s, "}")
		if first != -1 && last != -1 && last > first {
			s = s[first : last+1]
		}
	}
	return strings.TrimSpace(s)
}
