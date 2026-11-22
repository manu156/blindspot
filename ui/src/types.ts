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
  conditions?: Condition[] | null;
  line_range: [number, number];
  terminal: string;
  return_values?: string[] | null;
  block_ids?: number[] | null;
}

export interface AnalysisResult {
  file: string;
  function: string;
  function_range?: [number, number];
  total_paths: number;
  paths?: ExecutionPath[] | null;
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

export type BlindspotCategory = 'crash' | 'resource_leak' | 'correctness' | 'logic_gap';
export type BlindspotSeverity = 'critical' | 'high' | 'warning' | 'info';
export type BlindspotConfidence = 'proven' | 'potential';
export type BlindspotExposure = 'reachable' | 'unshielded_api' | 'internal';

export interface BlindspotIssue {
  id: string;
  category?: BlindspotCategory;
  type:
    | 'nil_dereference'
    | 'unchecked_error'
    | 'rollback_leak'
    | 'silent_fallthrough'
    | 'bounds_out_of_range'
    | 'unsafe_type_assertion'
    | 'nil_map_write'
    | 'context_leak'
    | string;
  confidence: BlindspotConfidence;
  severity: BlindspotSeverity;
  exposure?: BlindspotExposure;
  exposure_reason?: string;
  title: string;
  description: string;
  line: number;
  target?: string;
  remediation?: string;
  mock_payload?: Record<string, any>;
  path_ids?: string[];
  node_id?: string;
}

export interface Milestone {
  id: string;
  label: string;
  type: 'guard' | 'guard_pipeline' | 'business_logic' | 'error_exit' | 'side_effect' | 'blindspot_ghost';
  failure_exit?: string;
  error_block_id?: string;
  conditions_summary?: string;
  guard_steps?: GuardCheckStep[];
  mock_input?: Record<string, any>;
  code_lines: [number, number];
  path_ids?: string[] | null;
  blindspots?: BlindspotIssue[];
}

export interface MilestoneEdge {
  from: string;
  to: string;
  label?: string;
  edge_type: 'success' | 'error' | 'fallthrough' | 'ghost';
}

export interface MilestoneGraph {
  function_name: string;
  summary: string;
  milestones?: Milestone[] | null;
  edges?: MilestoneEdge[] | null;
  blindspots?: BlindspotIssue[];
}

export interface PipelineResult {
  analysis: AnalysisResult;
  prune_stats?: PruneStats;
  milestones?: MilestoneGraph;
  blindspots?: BlindspotIssue[];
}

export type EntryPointCategory = 'route' | 'cli' | 'public_api' | 'worker' | 'internal';

export interface RouteInfo {
  method: string;
  path: string;
  router: string;
}

export interface BlindspotSummary {
  total: number;
  proven: number;
  potential: number;
  reachable?: number;
  unshielded?: number;
  top_issues?: BlindspotIssue[];
}

export interface EntryPoint {
  id: string;
  name: string;
  package: string;
  file: string;
  line: number;
  category: EntryPointCategory;
  route_info?: RouteInfo;
  signature: string;
  blindspots?: BlindspotSummary;
}

export interface ProjectStats {
  total_entry_points: number;
  routes_count: number;
  cli_count: number;
  public_api_count: number;
  worker_count: number;
  vulnerable_count: number;
}

export interface ProjectManifest {
  name: string;
  root_path: string;
  entry_points: EntryPoint[];
  stats: ProjectStats;
}

export interface SourceResponse {
  file: string;
  lines: string[];
  total: number;
}


