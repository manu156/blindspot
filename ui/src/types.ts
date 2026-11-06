export interface Condition {
  raw: string;
  source: string;
  op: string;
  lhs: string;
  rhs: string;
  lhs_type: string;
  negated: boolean;
  source_line: number;
}

export interface ExecutionPath {
  id: string;
  conditions: Condition[];
  line_range: [number, number];
  terminal: string;
  return_values: string[];
  block_ids: number[];
}

export interface AnalysisResult {
  file: string;
  function: string;
  total_paths: number;
  paths: ExecutionPath[];
}

export interface PruneStats {
  total: number;
  feasible: number;
  pruned: number;
  errors: number;
}

export interface GuardCheckStep {
  id: string;
  condition: string;
  failure_exit: string;
  code_lines: [number, number];
}

export interface Milestone {
  id: string;
  label: string;
  type: 'guard' | 'guard_pipeline' | 'business_logic' | 'error_exit' | 'side_effect';
  failure_exit?: string;
  error_block_id?: string;
  conditions_summary?: string;
  guard_steps?: GuardCheckStep[];
  mock_input?: Record<string, any>;
  code_lines: [number, number];
  path_ids: string[];
}

export interface MilestoneEdge {
  from: string;
  to: string;
  label?: string;
  edge_type: 'success' | 'error' | 'fallthrough';
}

export interface MilestoneGraph {
  function_name: string;
  summary: string;
  milestones: Milestone[];
  edges: MilestoneEdge[];
}

export interface PipelineResult {
  analysis: AnalysisResult;
  prune_stats?: PruneStats;
  milestones?: MilestoneGraph;
}
