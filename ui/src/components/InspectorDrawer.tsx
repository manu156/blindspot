import React, { useState, useMemo, useRef, useCallback, useEffect } from 'react';
import { Milestone, ExecutionPath, Condition } from '../types';
import {
  X,
  Copy,
  Check,
  Terminal,
  ShieldCheck,
  Code,
  Play,
  OctagonX,
  ShieldAlert,
  Lock,
  GitBranch,
  ListFilter,
  FolderTree,
  AlertTriangle,
  ChevronRight,
  ChevronDown,
  Bug,
} from 'lucide-react';

interface InspectorDrawerProps {
  milestone: Milestone | null;
  allPaths: ExecutionPath[];
  onClose: () => void;
}

interface ConditionTreeNode {
  id: string;
  condition: Condition;
  children: ConditionTreeNode[];
  terminalPaths: {
    id: string;
    terminal: string;
    returnValues: string[];
  }[];
}

function buildConditionTree(
  variations: { path: ExecutionPath; diffConditions: Condition[] }[]
): ConditionTreeNode[] {
  interface TempNode {
    key: string;
    condition: Condition | null;
    children: Map<string, TempNode>;
    terminalPaths: { id: string; terminal: string; returnValues: string[] }[];
  }

  const root: TempNode = {
    key: 'root',
    condition: null,
    children: new Map(),
    terminalPaths: [],
  };

  (variations || []).forEach(({ path, diffConditions }) => {
    let curr = root;
    (diffConditions || []).forEach((c) => {
      const key = c.source || c.raw;
      if (!curr.children.has(key)) {
        curr.children.set(key, {
          key,
          condition: c,
          children: new Map(),
          terminalPaths: [],
        });
      }
      curr = curr.children.get(key)!;
    });

    curr.terminalPaths.push({
      id: path.id,
      terminal: path.terminal,
      returnValues: path.return_values || [],
    });
  });

  function convert(node: TempNode, pathPrefix: string = 'root'): ConditionTreeNode[] {
    const list: ConditionTreeNode[] = [];
    let idx = 0;
    (node.children || new Map()).forEach((child) => {
      const nodeId = `${pathPrefix}.${idx}_${child.key}`;
      idx++;
      list.push({
        id: nodeId,
        condition: child.condition!,
        children: convert(child, nodeId),
        terminalPaths: child.terminalPaths || [],
      });
    });
    return list;
  }

  return convert(root);
}

const DEPTH_PALETTE = [
  { border: '#38bdf8', bullet: '#38bdf8', badgeBg: 'rgba(56, 189, 248, 0.15)', badgeText: '#38bdf8' },
  { border: '#a855f7', bullet: '#c084fc', badgeBg: 'rgba(168, 85, 247, 0.15)', badgeText: '#c084fc' },
  { border: '#ec4899', bullet: '#f472b6', badgeBg: 'rgba(236, 72, 153, 0.15)', badgeText: '#f472b6' },
  { border: '#f59e0b', bullet: '#fbbf24', badgeBg: 'rgba(245, 158, 11, 0.15)', badgeText: '#fbbf24' },
];

interface ConditionTreeNodeViewProps {
  node: ConditionTreeNode;
  depth: number;
  registerHeader: (id: string, el: HTMLElement | null) => void;
  registerSubtree: (id: string, el: HTMLElement | null) => void;
}

const ConditionTreeNodeView: React.FC<ConditionTreeNodeViewProps> = ({
  node,
  depth,
  registerHeader,
  registerSubtree,
}) => {
  const hasChildren = node.children && node.children.length > 0;
  const theme = DEPTH_PALETTE[Math.min(depth, DEPTH_PALETTE.length - 1)];

  return (
    <div
      ref={(el) => registerSubtree(node.id, el)}
      data-node-id={node.id}
      style={{
        marginLeft: depth > 0 ? 12 : 0,
        position: 'relative',
        marginBottom: 4,
      }}
    >
      {/* Visual Guide Line for Tree Nesting */}
      {depth > 0 && (
        <div
          style={{
            position: 'absolute',
            left: -7,
            top: 0,
            bottom: 0,
            width: 1,
            backgroundColor: '#1e293b',
          }}
        />
      )}

      {/* Node Condition Header */}
      <div
        ref={(el) => registerHeader(node.id, el)}
        data-header-id={node.id}
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '5px 8px',
          borderRadius: 4,
          backgroundColor: depth % 2 === 0 ? 'rgba(15, 23, 42, 0.7)' : 'rgba(20, 30, 50, 0.4)',
          borderLeft: `3px solid ${theme.border}`,
          marginBottom: 4,
          minHeight: 28,
          boxSizing: 'border-box',
        }}
      >
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 6,
            fontSize: 11,
            fontFamily: 'JetBrains Mono, monospace',
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
            flex: 1,
            minWidth: 0,
          }}
        >
          {hasChildren ? (
            <GitBranch size={11} color={theme.bullet} style={{ flexShrink: 0 }} />
          ) : (
            <span style={{ color: theme.bullet, fontSize: 10, flexShrink: 0 }}>•</span>
          )}
          <span
            style={{
              color: '#e2e8f0',
              fontWeight: hasChildren ? 600 : 400,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
            }}
            title={node.condition.source || node.condition.raw}
          >
            {node.condition.source || node.condition.raw}
          </span>
        </div>

        {hasChildren && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 4,
              fontSize: 9,
              color: theme.badgeText,
              backgroundColor: theme.badgeBg,
              padding: '1px 5px',
              borderRadius: 3,
              fontFamily: 'JetBrains Mono, monospace',
              flexShrink: 0,
              marginLeft: 8,
              fontWeight: 700,
            }}
          >
            <span>L{depth}</span>
            <span style={{ opacity: 0.6 }}>·</span>
            <span>{node.children.length} {node.children.length === 1 ? 'branch' : 'branches'}</span>
          </div>
        )}
      </div>

      {/* Terminal Paths (Direct leaf outcomes) */}
      {node.terminalPaths.length > 0 && (
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            gap: 4,
            marginBottom: 6,
            paddingLeft: 8,
          }}
        >
          {node.terminalPaths.map((p) => {
            const isError = p.returnValues.some((r) => r.includes('Error') || r.includes('New'));
            return (
              <div
                key={p.id}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 4,
                  fontSize: 9,
                  fontFamily: 'JetBrains Mono, monospace',
                  backgroundColor: isError ? 'rgba(244, 63, 94, 0.15)' : 'rgba(16, 185, 129, 0.15)',
                  border: `1px solid ${isError ? 'rgba(244, 63, 94, 0.3)' : 'rgba(16, 185, 129, 0.3)'}`,
                  borderRadius: 3,
                  padding: '2px 5px',
                }}
              >
                <span style={{ color: '#94a3b8', fontWeight: 700 }}>{p.id}</span>
                <span style={{ color: isError ? '#f87171' : '#10b981' }}>
                  ➔ {p.returnValues.join(', ') || p.terminal}
                </span>
              </div>
            );
          })}
        </div>
      )}

      {/* Descendant Branch Nodes */}
      {node.children.map((child) => (
        <ConditionTreeNodeView
          key={child.id}
          node={child}
          depth={depth + 1}
          registerHeader={registerHeader}
          registerSubtree={registerSubtree}
        />
      ))}
    </div>
  );
};

export const InspectorDrawer: React.FC<InspectorDrawerProps> = ({
  milestone,
  allPaths,
  onClose,
}) => {
  const [copiedPayload, setCopiedPayload] = useState(false);
  const [pathViewMode, setPathViewMode] = useState<'flat' | 'tree'>('flat');
  const [enableSticky, setEnableSticky] = useState<boolean>(true);
  const [expandedPotential, setExpandedPotential] = useState<boolean>(false);

  // Extract formally proven vs potential blindspots
  const provenBlindspots = useMemo(() => {
    return (milestone?.blindspots || []).filter((b) => b.confidence === 'proven');
  }, [milestone]);

  const potentialBlindspots = useMemo(() => {
    return (milestone?.blindspots || []).filter((b) => b.confidence === 'potential');
  }, [milestone]);

  // Find corresponding execution paths
  const matchingPaths = useMemo(() => {
    if (!milestone) return [];
    const paths = allPaths || [];
    const pids = milestone.path_ids || [];
    return paths.filter((p) => pids.includes(p.id));
  }, [milestone, allPaths]);

  // Analyze common conditions vs divergent path variations
  const { commonConditions, pathVariations } = useMemo(() => {
    if (!milestone || !matchingPaths || matchingPaths.length === 0) {
      return { commonConditions: [], pathVariations: [] };
    }

    if (matchingPaths.length === 1) {
      return {
        commonConditions: matchingPaths[0].conditions || [],
        pathVariations: [
          {
            path: matchingPaths[0],
            diffConditions: [],
          },
        ],
      };
    }

    const pathCount = matchingPaths.length;
    const conditionCounts = new Map<string, { condition: Condition; count: number }>();

    matchingPaths.forEach((path) => {
      const seenInPath = new Set<string>();
      (path.conditions || []).forEach((c) => {
        const key = c.source || c.raw;
        if (!seenInPath.has(key)) {
          seenInPath.add(key);
          const existing = conditionCounts.get(key);
          if (existing) {
            existing.count++;
          } else {
            conditionCounts.set(key, { condition: c, count: 1 });
          }
        }
      });
    });

    const commonKeys = new Set<string>();
    conditionCounts.forEach((val, key) => {
      if (val.count === pathCount) {
        commonKeys.add(key);
      }
    });

    // Preserve the natural order of common conditions from the first path
    const commonConditions: Condition[] = [];
    const addedCommon = new Set<string>();
    (matchingPaths[0]?.conditions || []).forEach((c) => {
      const key = c.source || c.raw;
      if (commonKeys.has(key) && !addedCommon.has(key)) {
        addedCommon.add(key);
        commonConditions.push(c);
      }
    });

    // Differentiating conditions per path
    const pathVariations = matchingPaths.map((path) => ({
      path,
      diffConditions: (path.conditions || []).filter((c) => !commonKeys.has(c.source || c.raw)),
    }));

    return { commonConditions, pathVariations };
  }, [milestone, matchingPaths]);

  const conditionTree = useMemo(() => {
    return buildConditionTree(pathVariations);
  }, [pathVariations]);

  // VS Code / IntelliJ Sticky Scroll State & Controller
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const refRegistry = useRef<Map<string, { headerEl: HTMLElement; subtreeEl: HTMLElement }>>(new Map());
  const [stickyChain, setStickyChain] = useState<{ node: ConditionTreeNode; depth: number; headerEl: HTMLElement }[]>([]);
  const [pushUpOffset, setPushUpOffset] = useState<number>(0);
  const rafRef = useRef<number | null>(null);

  const registerHeader = useCallback((id: string, el: HTMLElement | null) => {
    if (el) {
      const entry = refRegistry.current.get(id) || ({} as any);
      entry.headerEl = el;
      refRegistry.current.set(id, entry);
    }
  }, []);

  const registerSubtree = useCallback((id: string, el: HTMLElement | null) => {
    if (el) {
      const entry = refRegistry.current.get(id) || ({} as any);
      entry.subtreeEl = el;
      refRegistry.current.set(id, entry);
    } else {
      refRegistry.current.delete(id);
    }
  }, []);

  const updateStickyLines = useCallback(() => {
    if (!scrollContainerRef.current || !enableSticky) {
      setStickyChain([]);
      setPushUpOffset(0);
      return;
    }
    const containerRect = scrollContainerRef.current.getBoundingClientRect();
    const containerTop = containerRect.top;

    function findActiveSticky(
      nodes: ConditionTreeNode[],
      depth: number,
      currentStickyTop: number
    ): { node: ConditionTreeNode; depth: number; headerEl: HTMLElement; subtreeEl: HTMLElement }[] {
      for (const node of nodes) {
        if (!node.children || node.children.length === 0) continue;

        const refs = refRegistry.current.get(node.id);
        if (!refs || !refs.headerEl || !refs.subtreeEl) continue;

        const headerRect = refs.headerEl.getBoundingClientRect();
        const subtreeRect = refs.subtreeEl.getBoundingClientRect();

        // Header has scrolled to or past the sticky edge
        const isHeaderPast = headerRect.top <= currentStickyTop + 2;
        // Subtree has not completely scrolled off
        const isSubtreeActive = subtreeRect.bottom > currentStickyTop + 24;

        if (isHeaderPast && isSubtreeActive) {
          const nextStickyTop = currentStickyTop + 28;
          const childChain = findActiveSticky(node.children, depth + 1, nextStickyTop);
          return [
            { node, depth, headerEl: refs.headerEl, subtreeEl: refs.subtreeEl },
            ...childChain,
          ];
        }
      }
      return [];
    }

    const activeChain = findActiveSticky(conditionTree, 0, containerTop);

    // Calculate smooth push-up translation if the last active subtree is ending
    let pushUp = 0;
    if (activeChain.length > 0) {
      const last = activeChain[activeChain.length - 1];
      const stickyBarBottom = containerTop + activeChain.length * 28;
      const subtreeBottom = last.subtreeEl.getBoundingClientRect().bottom;
      if (subtreeBottom < stickyBarBottom) {
        pushUp = subtreeBottom - stickyBarBottom;
      }
    }

    setPushUpOffset(pushUp);
    setStickyChain(activeChain.map(({ node, depth, headerEl }) => ({ node, depth, headerEl })));
  }, [conditionTree]);

  const handleScroll = useCallback(() => {
    if (rafRef.current !== null) return;
    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = null;
      updateStickyLines();
    });
  }, [updateStickyLines]);

  // Synchronize on tree data change, view mode switch, or sticky toggle
  useEffect(() => {
    refRegistry.current.clear();
    setStickyChain([]);
    setPushUpOffset(0);
    if (!enableSticky) return;
    const timer = setTimeout(updateStickyLines, 60);
    return () => clearTimeout(timer);
  }, [conditionTree, pathViewMode, enableSticky, updateStickyLines]);

  const handleJumpToNode = (headerEl: HTMLElement) => {
    if (!scrollContainerRef.current) return;
    const containerRect = scrollContainerRef.current.getBoundingClientRect();
    const targetRect = headerEl.getBoundingClientRect();
    scrollContainerRef.current.scrollBy({
      top: targetRect.top - containerRect.top - 4,
      behavior: 'smooth',
    });
  };

  // Early return ONLY after all hooks are evaluated
  if (!milestone) return null;

  const mockInput = milestone.mock_input || {};
  const mockInputJSON = JSON.stringify(mockInput, null, 2);

  const handleCopyPayload = () => {
    navigator.clipboard.writeText(mockInputJSON);
    setCopiedPayload(true);
    setTimeout(() => setCopiedPayload(false), 2000);
  };

  return (
    <div
      style={{
        position: 'absolute',
        top: 0,
        right: 0,
        width: 440,
        height: '100%',
        backgroundColor: '#0f172a',
        borderLeft: '1px solid #1e293b',
        boxShadow: '-8px 0 32px rgba(0, 0, 0, 0.5)',
        zIndex: 50,
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden',
      }}
    >
      {/* Header */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '16px 20px',
          borderBottom: '1px solid #1e293b',
          backgroundColor: '#141e33',
          flexShrink: 0,
        }}
      >
        <div>
          <span
            style={{
              fontSize: 10,
              fontWeight: 700,
              textTransform: 'uppercase',
              color: milestone.type.includes('guard') ? '#f59e0b' : '#38bdf8',
              letterSpacing: '0.05em',
            }}
          >
            {milestone.type.replace('_', ' ')}
          </span>
          <h2 style={{ fontSize: 16, fontWeight: 700, color: '#f8fafc', marginTop: 2 }}>
            {milestone.label}
          </h2>
        </div>
        <button
          onClick={onClose}
          style={{
            background: 'transparent',
            border: 'none',
            color: '#94a3b8',
            cursor: 'pointer',
            padding: 4,
            borderRadius: 4,
          }}
        >
          <X size={18} />
        </button>
      </div>

      {/* Body */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          overflowY: 'auto',
          padding: 20,
          display: 'flex',
          flexDirection: 'column',
        }}
      >
        {/* Source Code Range */}
        <div style={{ marginBottom: 16, flexShrink: 0 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 6 }}>
            <Code size={13} color="#94a3b8" />
            <span style={{ fontSize: 11, fontWeight: 700, color: '#94a3b8', textTransform: 'uppercase' }}>
              Target Source Lines
            </span>
          </div>
          <div
            style={{
              backgroundColor: '#141e33',
              border: '1px solid #1e293b',
              borderRadius: 6,
              padding: '6px 12px',
              fontFamily: 'JetBrains Mono, monospace',
              fontSize: 12,
              color: '#38bdf8',
            }}
          >
            Lines {milestone.code_lines?.[0] || 0}
            {milestone.code_lines?.[1] && milestone.code_lines[1] > 0 ? `–${milestone.code_lines[1]}` : ''}
          </div>
        </div>

        {/* 1. Formally Proven Blindspots (High Confidence / SMT Ground Truth) */}
        {provenBlindspots.length > 0 && (
          <div style={{ marginBottom: 16, flexShrink: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 6 }}>
              <AlertTriangle size={14} color="#f43f5e" />
              <span style={{ fontSize: 11, fontWeight: 800, color: '#f87171', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                Formally Proven Defects ({provenBlindspots.length})
              </span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {provenBlindspots.map((issue) => (
                <div
                  key={issue.id}
                  style={{
                    backgroundColor: 'rgba(244, 63, 94, 0.1)',
                    border: '1px solid rgba(244, 63, 94, 0.4)',
                    borderRadius: 6,
                    padding: 10,
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4 }}>
                    <span style={{ fontSize: 12, fontWeight: 700, color: '#fecdd3' }}>
                      {issue.title}
                    </span>
                    <div style={{ display: 'flex', gap: 4, alignItems: 'center', flexWrap: 'wrap' }}>
                      {issue.category && (
                        <span
                          style={{
                            fontSize: 9,
                            fontFamily: 'JetBrains Mono, monospace',
                            fontWeight: 700,
                            backgroundColor: 'rgba(56, 189, 248, 0.15)',
                            color: '#38bdf8',
                            padding: '1px 5px',
                            borderRadius: 3,
                          }}
                        >
                          {issue.category.toUpperCase()}
                        </span>
                      )}
                      {issue.exposure && (
                        <span
                          style={{
                            fontSize: 9,
                            fontFamily: 'JetBrains Mono, monospace',
                            fontWeight: 700,
                            backgroundColor:
                              issue.exposure === 'reachable'
                                ? 'rgba(244, 63, 94, 0.2)'
                                : 'rgba(245, 158, 11, 0.2)',
                            color: issue.exposure === 'reachable' ? '#f43f5e' : '#f59e0b',
                            padding: '1px 5px',
                            borderRadius: 3,
                          }}
                        >
                          {issue.exposure === 'unshielded_api' ? 'UNSHIELDED API' : issue.exposure.toUpperCase()}
                        </span>
                      )}
                      <span
                        style={{
                          fontSize: 9,
                          fontFamily: 'JetBrains Mono, monospace',
                          fontWeight: 700,
                          backgroundColor:
                            issue.severity === 'critical'
                              ? '#f43f5e'
                              : issue.severity === 'high'
                              ? '#ea580c'
                              : issue.severity === 'warning'
                              ? '#d97706'
                              : '#64748b',
                          color: '#fff',
                          padding: '1px 5px',
                          borderRadius: 3,
                        }}
                      >
                        L{issue.line} · {issue.severity.toUpperCase()}
                      </span>
                    </div>
                  </div>
                  {issue.exposure_reason && (
                    <div
                      style={{
                        fontSize: 10,
                        color: '#fbbf24',
                        backgroundColor: 'rgba(245, 158, 11, 0.1)',
                        borderLeft: '2px solid #f59e0b',
                        padding: '4px 8px',
                        borderRadius: 2,
                        marginBottom: 6,
                        lineHeight: 1.3,
                      }}
                    >
                      {issue.exposure_reason}
                    </div>
                  )}
                  <div style={{ fontSize: 11, color: '#e2e8f0', marginBottom: 6, lineHeight: 1.4 }}>
                    {issue.description}
                  </div>
                  {issue.remediation && (
                    <div
                      style={{
                        fontSize: 10,
                        color: '#38bdf8',
                        fontFamily: 'JetBrains Mono, monospace',
                        backgroundColor: 'rgba(15, 23, 42, 0.6)',
                        padding: '5px 8px',
                        borderRadius: 4,
                        marginBottom: issue.mock_payload ? 6 : 0,
                      }}
                    >
                      Fix: {issue.remediation}
                    </div>
                  )}
                  {issue.mock_payload && (
                    <pre
                      style={{
                        backgroundColor: '#0a0e17',
                        border: '1px solid #1e293b',
                        borderRadius: 4,
                        padding: '6px 8px',
                        fontSize: 10,
                        color: '#f87171',
                        margin: 0,
                        overflowX: 'auto',
                      }}
                    >
                      {JSON.stringify(issue.mock_payload, null, 2)}
                    </pre>
                  )}
                </div>
              ))}
            </div>
          </div>
        )}

        {/* 2. Potential / Unsure Blindspots (Tier 2: Collapsed by Default) */}
        {potentialBlindspots.length > 0 && (
          <div style={{ marginBottom: 16, flexShrink: 0 }}>
            <div
              onClick={() => setExpandedPotential(!expandedPotential)}
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                padding: '6px 10px',
                borderRadius: 6,
                backgroundColor: 'rgba(245, 158, 11, 0.08)',
                border: '1px solid rgba(245, 158, 11, 0.3)',
                cursor: 'pointer',
                userSelect: 'none',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                {expandedPotential ? <ChevronDown size={14} color="#f59e0b" /> : <ChevronRight size={14} color="#f59e0b" />}
                <span style={{ fontSize: 11, fontWeight: 700, color: '#fbbf24', textTransform: 'uppercase' }}>
                  Potential Edge Cases ({potentialBlindspots.length})
                </span>
              </div>
              <span
                style={{
                  fontSize: 9,
                  fontFamily: 'JetBrains Mono, monospace',
                  color: '#fbbf24',
                  backgroundColor: 'rgba(245, 158, 11, 0.15)',
                  padding: '1px 6px',
                  borderRadius: 3,
                }}
              >
                {expandedPotential ? 'Hide' : 'Unconfirmed · Audit'}
              </span>
            </div>

            {expandedPotential && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6, marginTop: 6 }}>
                {potentialBlindspots.map((issue) => (
                  <div
                    key={issue.id}
                    style={{
                      backgroundColor: '#0f172a',
                      border: '1px solid #1e293b',
                      borderRadius: 6,
                      padding: 8,
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4 }}>
                      <span style={{ fontSize: 11, fontWeight: 700, color: '#fbbf24' }}>
                        {issue.title}
                      </span>
                      <span style={{ fontSize: 9, color: '#64748b', fontFamily: 'JetBrains Mono, monospace' }}>
                        L{issue.line}
                      </span>
                    </div>
                    <div style={{ fontSize: 10, color: '#94a3b8', lineHeight: 1.4, marginBottom: 4 }}>
                      {issue.description}
                    </div>
                    {issue.remediation && (
                      <div style={{ fontSize: 10, color: '#38bdf8', fontFamily: 'JetBrains Mono, monospace' }}>
                        {issue.remediation}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {/* Deterministic Mock Payload (Moved to Top) */}
        <div style={{ marginBottom: 16, flexShrink: 0 }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 6,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <Play size={13} color="#10b981" />
              <span style={{ fontSize: 11, fontWeight: 700, color: '#94a3b8', textTransform: 'uppercase' }}>
                Deterministic Mock Payload
              </span>
            </div>
            <button
              onClick={handleCopyPayload}
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 4,
                backgroundColor: '#1e293b',
                border: 'none',
                color: '#cbd5e1',
                padding: '3px 8px',
                borderRadius: 4,
                fontSize: 10,
                cursor: 'pointer',
              }}
            >
              {copiedPayload ? <Check size={11} color="#10b981" /> : <Copy size={11} />}
              <span>{copiedPayload ? 'Copied' : 'Copy JSON'}</span>
            </button>
          </div>
          <pre
            style={{
              backgroundColor: '#0a0e17',
              border: '1px solid #1e293b',
              borderRadius: 6,
              padding: 10,
              fontSize: 11,
              color: '#38bdf8',
              overflowX: 'auto',
              maxHeight: 110,
              overflowY: 'auto',
              margin: 0,
            }}
          >
            {mockInputJSON}
          </pre>
        </div>

        {/* Early Error Exit (On Failure) */}
        {milestone.failure_exit && (
          <div style={{ marginBottom: 16, flexShrink: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 6 }}>
              <OctagonX size={13} color="#f43f5e" />
              <span style={{ fontSize: 11, fontWeight: 700, color: '#f87171', textTransform: 'uppercase' }}>
                Early Error Exit (On Failure)
              </span>
            </div>
            <div
              style={{
                backgroundColor: 'rgba(244, 63, 94, 0.08)',
                border: '1px solid rgba(244, 63, 94, 0.3)',
                borderRadius: 6,
                padding: '8px 12px',
                fontFamily: 'JetBrains Mono, monospace',
                fontSize: 11,
                color: '#fecdd3',
              }}
            >
              {milestone.failure_exit}
            </div>
          </div>
        )}

        {/* Guard Pipeline Case Checks */}
        {milestone.guard_steps && milestone.guard_steps.length > 0 && (
          <div style={{ marginBottom: 16, flexShrink: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 6 }}>
              <ShieldAlert size={13} color="#f59e0b" />
              <span style={{ fontSize: 11, fontWeight: 700, color: '#f59e0b', textTransform: 'uppercase' }}>
                Pipeline Case Guards ({milestone.guard_steps.length} Checks)
              </span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {milestone.guard_steps.map((step, i) => (
                <div
                  key={step.id || i}
                  style={{
                    backgroundColor: '#0a0e17',
                    border: '1px solid #1e293b',
                    borderRadius: 6,
                    padding: '8px 10px',
                    fontFamily: 'JetBrains Mono, monospace',
                  }}
                >
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, marginBottom: 4 }}>
                    <span style={{ color: '#f59e0b', fontWeight: 700 }}>
                      case <span style={{ color: '#38bdf8' }}>{step.condition}</span>
                    </span>
                    {step.code_lines && step.code_lines[0] > 0 && (
                      <span style={{ color: '#64748b', fontSize: 10 }}>
                        L{step.code_lines[0]}
                      </span>
                    )}
                  </div>
                  <div style={{ fontSize: 11, color: '#fca5a5', paddingLeft: 8 }}>
                    ➔ <span style={{ color: '#fecdd3' }}>{step.failure_exit}</span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* SMT Feasibility Constraints: Common Prerequisites + Path Variations */}
        <div
          style={{
            flex: 1,
            minHeight: 0,
            display: 'flex',
            flexDirection: 'column',
          }}
        >
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 8,
              flexShrink: 0,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <Terminal size={14} color="#a855f7" />
              <span style={{ fontSize: 11, fontWeight: 700, color: '#94a3b8', textTransform: 'uppercase' }}>
                Formally Verified Paths ({matchingPaths.length})
              </span>
            </div>

            {/* Mode Switcher: Flat vs Tree */}
            <div
              style={{
                display: 'flex',
                backgroundColor: '#0a0e17',
                border: '1px solid #1e293b',
                borderRadius: 6,
                padding: 2,
              }}
            >
              <button
                onClick={() => setPathViewMode('flat')}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 4,
                  padding: '3px 8px',
                  fontSize: 10,
                  fontWeight: 600,
                  border: 'none',
                  borderRadius: 4,
                  cursor: 'pointer',
                  backgroundColor: pathViewMode === 'flat' ? '#1e293b' : 'transparent',
                  color: pathViewMode === 'flat' ? '#38bdf8' : '#64748b',
                }}
                title="Common prerequisites + flat path variations"
              >
                <ListFilter size={11} />
                <span>Flat</span>
              </button>
              <button
                onClick={() => setPathViewMode('tree')}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 4,
                  padding: '3px 8px',
                  fontSize: 10,
                  fontWeight: 600,
                  border: 'none',
                  borderRadius: 4,
                  cursor: 'pointer',
                  backgroundColor: pathViewMode === 'tree' ? '#1e293b' : 'transparent',
                  color: pathViewMode === 'tree' ? '#38bdf8' : '#64748b',
                }}
                title="Hierarchical decision tree following branch forks"
              >
                <FolderTree size={11} />
                <span>Tree</span>
              </button>
            </div>
          </div>

          {matchingPaths.length === 0 ? (
            <div style={{ fontSize: 12, color: '#64748b' }}>No direct paths mapped</div>
          ) : (
            <div
              style={{
                flex: 1,
                minHeight: 0,
                display: 'flex',
                flexDirection: 'column',
              }}
            >
              {/* 1. Common Conditions (Shared across ALL paths visiting this node) */}
              {commonConditions && commonConditions.length > 0 && (
                <div style={{ marginBottom: 12, flexShrink: 0 }}>
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      marginBottom: 5,
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
                      <Lock size={11} color="#10b981" />
                      <span
                        style={{
                          fontSize: 10,
                          fontWeight: 800,
                          color: '#10b981',
                          textTransform: 'uppercase',
                          letterSpacing: '0.04em',
                        }}
                      >
                        Common Prerequisites ({commonConditions.length})
                      </span>
                    </div>
                    <span style={{ fontSize: 9, color: '#64748b', fontFamily: 'JetBrains Mono, monospace' }}>
                      Shared by all {matchingPaths.length} paths
                    </span>
                  </div>

                  <div
                    style={{
                      backgroundColor: '#0a1322',
                      border: '1px solid rgba(16, 185, 129, 0.3)',
                      borderRadius: 6,
                      padding: '8px 10px',
                      maxHeight: 140,
                      overflowY: 'auto',
                    }}
                  >
                    {(commonConditions || []).map((c, i) => (
                      <div
                        key={i}
                        style={{
                          display: 'flex',
                          alignItems: 'baseline',
                          gap: 6,
                          fontSize: 11,
                          fontFamily: 'JetBrains Mono, monospace',
                          padding: '2px 0',
                        }}
                      >
                        <span style={{ color: '#10b981', fontWeight: 700 }}>✓</span>
                        <span style={{ color: '#38bdf8' }}>{c.source || c.raw}</span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* 2. Path Variations / Differentiating Conditions */}
              <div
                style={{
                  flex: 1,
                  minHeight: 0,
                  display: 'flex',
                  flexDirection: 'column',
                }}
              >
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    marginBottom: 6,
                    flexShrink: 0,
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
                    <GitBranch size={11} color="#c084fc" />
                    <span
                      style={{
                        fontSize: 10,
                        fontWeight: 800,
                        color: '#c084fc',
                        textTransform: 'uppercase',
                        letterSpacing: '0.04em',
                      }}
                    >
                      {pathViewMode === 'tree' ? 'Nested Condition Tree' : 'Branch Differences'}{' '}
                      ({pathVariations.length} Paths)
                    </span>
                  </div>

                  {pathViewMode === 'tree' && (
                    <label
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 5,
                        fontSize: 10,
                        fontWeight: 600,
                        color: enableSticky ? '#38bdf8' : '#64748b',
                        cursor: 'pointer',
                        userSelect: 'none',
                        fontFamily: 'JetBrains Mono, monospace',
                      }}
                      title="Toggle sticky ancestor headers when scrolling the tree"
                    >
                      <input
                        type="checkbox"
                        checked={enableSticky}
                        onChange={(e) => setEnableSticky(e.target.checked)}
                        style={{
                          accentColor: '#38bdf8',
                          cursor: 'pointer',
                          width: 12,
                          height: 12,
                        }}
                      />
                      <span>Sticky</span>
                    </label>
                  )}
                </div>

                {pathViewMode === 'tree' ? (
                  /* NESTED TREE VIEW WITH VS CODE / INTELLIJ STICKY SCROLL */
                  <div
                    style={{
                      flex: 1,
                      minHeight: 160,
                      display: 'flex',
                      flexDirection: 'column',
                      position: 'relative',
                      overflow: 'hidden',
                      borderRadius: 6,
                      border: '1px solid #1e293b',
                      backgroundColor: '#090d16',
                    }}
                  >
                    {/* Sticky Ancestor Header Bar Overlay (pinned to top of viewport) */}
                    {stickyChain.length > 0 && enableSticky && (
                      <div
                        onWheel={(e) => {
                          if (scrollContainerRef.current) {
                            scrollContainerRef.current.scrollTop += e.deltaY;
                          }
                        }}
                        style={{
                          position: 'absolute',
                          top: 0,
                          left: 0,
                          right: 0,
                          zIndex: 20,
                          backgroundColor: '#0c1322',
                          borderBottom: '1px solid #1e293b',
                          boxShadow: '0 4px 14px rgba(0, 0, 0, 0.75)',
                          transform: `translateY(${pushUpOffset}px)`,
                          transition: 'transform 0.04s ease-out',
                        }}
                      >
                        {stickyChain.map(({ node, depth, headerEl }, idx) => {
                          const theme = DEPTH_PALETTE[Math.min(depth, DEPTH_PALETTE.length - 1)];
                          return (
                            <div
                              key={node.id}
                              onClick={() => handleJumpToNode(headerEl)}
                              title={`Jump to ${node.condition.source || node.condition.raw}`}
                              style={{
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'space-between',
                                padding: '4px 8px',
                                paddingLeft: 8 + depth * 12,
                                height: 28,
                                boxSizing: 'border-box',
                                backgroundColor: idx % 2 === 0 ? '#0f172a' : '#141e33',
                                borderLeft: `3px solid ${theme.border}`,
                                borderBottom: idx < stickyChain.length - 1 ? '1px solid rgba(30, 41, 59, 0.5)' : 'none',
                                cursor: 'pointer',
                              }}
                            >
                              <div
                                style={{
                                  display: 'flex',
                                  alignItems: 'center',
                                  gap: 6,
                                  fontSize: 11,
                                  fontFamily: 'JetBrains Mono, monospace',
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                  flex: 1,
                                  minWidth: 0,
                                }}
                              >
                                <GitBranch size={11} color={theme.bullet} style={{ flexShrink: 0 }} />
                                <span
                                  style={{
                                    color: '#f8fafc',
                                    fontWeight: 600,
                                    overflow: 'hidden',
                                    textOverflow: 'ellipsis',
                                    whiteSpace: 'nowrap',
                                  }}
                                >
                                  {node.condition.source || node.condition.raw}
                                </span>
                              </div>

                              <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexShrink: 0, marginLeft: 8 }}>
                                <span
                                  style={{
                                    fontSize: 9,
                                    color: theme.badgeText,
                                    backgroundColor: theme.badgeBg,
                                    padding: '1px 5px',
                                    borderRadius: 3,
                                    fontFamily: 'JetBrains Mono, monospace',
                                    fontWeight: 700,
                                  }}
                                >
                                  L{depth} · {node.children.length} {node.children.length === 1 ? 'branch' : 'branches'}
                                </span>
                                <span style={{ fontSize: 9, color: '#64748b', fontFamily: 'JetBrains Mono, monospace' }}>
                                  ↑ jump
                                </span>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}

                    {/* Scrollable Tree Container */}
                    <div
                      ref={scrollContainerRef}
                      onScroll={handleScroll}
                      style={{
                        flex: 1,
                        minHeight: 0,
                        overflowY: 'auto',
                        overflowX: 'hidden',
                        padding: 8,
                      }}
                    >
                      {conditionTree.length === 0 ? (
                        <div style={{ fontSize: 11, color: '#64748b', fontStyle: 'italic', padding: 8 }}>
                          (All paths conclude under common prerequisites)
                        </div>
                      ) : (
                        conditionTree.map((child) => (
                          <ConditionTreeNodeView
                            key={child.id}
                            node={child}
                            depth={0}
                            registerHeader={registerHeader}
                            registerSubtree={registerSubtree}
                          />
                        ))
                      )}
                    </div>
                  </div>
                ) : (
                  /* FLAT VIEW */
                  <div
                    style={{
                      flex: 1,
                      minHeight: 160,
                      overflowY: 'auto',
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 6,
                    }}
                  >
                    {pathVariations.map(({ path, diffConditions }) => {
                      const isErrorPath = path.return_values?.some(
                        (r) => r.includes('Error') || r.includes('New')
                      );
                      return (
                        <div
                          key={path.id}
                          style={{
                            backgroundColor: '#0a0e17',
                            border: '1px solid #1e293b',
                            borderRadius: 6,
                            padding: '8px 10px',
                          }}
                        >
                          <div
                            style={{
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'space-between',
                              marginBottom: (diffConditions?.length || 0) > 0 ? 4 : 0,
                            }}
                          >
                            <span
                              style={{
                                fontSize: 10,
                                fontWeight: 700,
                                color: '#94a3b8',
                                fontFamily: 'JetBrains Mono, monospace',
                              }}
                            >
                              {path.id}
                            </span>
                            <span
                              style={{
                                fontSize: 9,
                                fontWeight: 600,
                                padding: '1px 6px',
                                borderRadius: 4,
                                backgroundColor: isErrorPath
                                   ? 'rgba(244, 63, 94, 0.15)'
                                   : 'rgba(16, 185, 129, 0.15)',
                                color: isErrorPath ? '#f43f5e' : '#10b981',
                                fontFamily: 'JetBrains Mono, monospace',
                              }}
                            >
                              {path.terminal}: {path.return_values?.join(', ') || 'return'}
                            </span>
                          </div>

                          {(diffConditions?.length || 0) === 0 ? (
                            <div style={{ fontSize: 10, color: '#64748b', fontStyle: 'italic', paddingLeft: 2 }}>
                              (Follows common prerequisites directly)
                            </div>
                          ) : (
                            (diffConditions || []).map((c, i) => (
                              <div
                                key={i}
                                style={{
                                  display: 'flex',
                                  alignItems: 'baseline',
                                  gap: 6,
                                  fontSize: 11,
                                  fontFamily: 'JetBrains Mono, monospace',
                                  padding: '1px 0',
                                }}
                              >
                                <span style={{ color: '#c084fc', fontSize: 10 }}>•</span>
                                <span style={{ color: '#e2e8f0' }}>{c.source || c.raw}</span>
                              </div>
                            ))
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
