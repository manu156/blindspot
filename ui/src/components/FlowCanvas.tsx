import React, { useMemo, useCallback, useState, useEffect } from 'react';
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  useNodesState,
  useEdgesState,
  Node,
  Edge,
  MarkerType,
} from '@xyflow/react';
import dagre from '@dagrejs/dagre';
import { Zap, GitFork } from 'lucide-react';
import { MilestoneGraph, Milestone } from '../types';
import { MilestoneNode } from './nodes/MilestoneNode';
import { GuardNode } from './nodes/GuardNode';
import { GuardPipelineNode } from './nodes/GuardPipelineNode';
import { ErrorExitNode } from './nodes/ErrorExitNode';
import { GhostNode } from './nodes/GhostNode';

const nodeTypes = {
  milestone: MilestoneNode,
  guard: GuardNode,
  guard_pipeline: GuardPipelineNode,
  error_exit: ErrorExitNode,
  blindspot_ghost: GhostNode,
};

interface FlowCanvasProps {
  milestoneGraph: MilestoneGraph;
  onSelectMilestone: (milestone: Milestone | null) => void;
  selectedMilestoneId?: string;
}

const nodeWidth = 280;
const nodeHeight = 110;

const getLayoutedElements = (
  milestones?: Milestone[] | null,
  graphEdges?: MilestoneGraph['edges'] | null,
  selectedId?: string,
  isLinearMode: boolean = true
) => {
  const safeMilestones = milestones || [];
  const safeEdges = graphEdges || [];

  const dagreGraph = new dagre.graphlib.Graph();
  dagreGraph.setDefaultEdgeLabel(() => ({}));
  dagreGraph.setGraph({ rankdir: 'TB', nodesep: 60, ranksep: 75 });

  // Map of nodes
  const initialNodes: Node[] = [];
  const initialEdges: Edge[] = [];

  // Determine absorbed error exit blocks in linear mode
  const absorbedErrorBlockIDs = new Set<string>();
  if (isLinearMode) {
    safeMilestones.forEach((m) => {
      if (m.type === 'guard' && m.error_block_id) {
        absorbedErrorBlockIDs.add(m.error_block_id);
      }
    });
    safeEdges.forEach((edge) => {
      const fromNode = safeMilestones.find((m) => m.id === edge.from);
      if (fromNode?.type === 'guard' && edge.edge_type === 'error') {
        absorbedErrorBlockIDs.add(edge.to);
      }
    });
  }

  // Filter nodes for layout
  const activeMilestones = safeMilestones.filter(
    (m) => !isLinearMode || !absorbedErrorBlockIDs.has(m.id)
  );

  // Add all active milestone nodes to dagre
  activeMilestones.forEach((m) => {
    const isGhost = m.type === 'blindspot_ghost';
    const isError = m.type === 'error_exit';
    const isGuard = m.type === 'guard';
    const isPipeline = m.type === 'guard_pipeline';
    const numSteps = m.guard_steps?.length || 1;
    const width = isGhost ? 260 : isPipeline ? 360 : isGuard ? 300 : isError ? 220 : nodeWidth;
    const height = isGhost ? 90 : isPipeline ? 75 + numSteps * 44 : isGuard ? 115 : isError ? 65 : nodeHeight;
    dagreGraph.setNode(m.id, { width, height });
    initialNodes.push({
      id: m.id,
      type: isGhost ? 'blindspot_ghost' : isPipeline ? 'guard_pipeline' : isGuard ? 'guard' : isError ? 'error_exit' : 'milestone',
      position: { x: 0, y: 0 },
      data: { ...m, selected: m.id === selectedId },
    });
  });

  // Process edges
  safeEdges.forEach((edge, index) => {
    // Skip self-loops if any
    if (edge.from === edge.to) return;

    // In linear mode, suppress error edges leading to absorbed error exits
    if (isLinearMode && absorbedErrorBlockIDs.has(edge.to)) {
      return;
    }

    // Check if target exists in dagre
    if (!dagreGraph.hasNode(edge.to)) {
      dagreGraph.setNode(edge.to, { width: 220, height: 60 });
    }
    if (!dagreGraph.hasNode(edge.from)) {
      dagreGraph.setNode(edge.from, { width: nodeWidth, height: nodeHeight });
    }

    dagreGraph.setEdge(edge.from, edge.to);

    const isGhost = edge.edge_type === 'ghost';
    const isError = edge.edge_type === 'error';
    const isSuccess = edge.edge_type === 'success';
    const isGuard = safeMilestones.find((m) => m.id === edge.from)?.type === 'guard';

    initialEdges.push({
      id: `e_${edge.from}_${edge.to}_${index}`,
      source: edge.from,
      target: edge.to,
      sourceHandle: isGuard && isError ? 'error' : isGuard && isSuccess ? 'success' : undefined,
      className: isGhost ? 'edge-ghost' : isError ? 'edge-error' : isSuccess ? 'edge-success' : 'edge-fallthrough',
      label: edge.label,
      labelStyle: {
        fill: isGhost || isError ? '#f87171' : isSuccess ? '#34d399' : '#94a3b8',
        fontSize: 10,
        fontFamily: 'JetBrains Mono, monospace',
      },
      labelBgStyle: {
        fill: isGhost || isError ? '#26121b' : '#141e33',
        stroke: isGhost || isError ? '#f43f5e' : '#1e293b',
        strokeWidth: 1,
        rx: 4,
        ry: 4,
      },
      labelBgPadding: [6, 3],
      animated: isGhost || isError,
      style: isGhost ? { stroke: '#f43f5e', strokeDasharray: '4 4' } : undefined,
      markerEnd: {
        type: MarkerType.ArrowClosed,
        color: isGhost || isError ? '#f43f5e' : isSuccess ? '#10b981' : '#06b6d4',
      },
    });
  });

  // Run layout
  dagre.layout(dagreGraph);

  const layoutedNodes = initialNodes.map((node) => {
    const nodeWithPos = dagreGraph.node(node.id);
    const isError = node.type === 'error_exit';
    const isGuard = node.type === 'guard';
    const isPipeline = node.type === 'guard_pipeline';
    const m = safeMilestones.find((x) => x.id === node.id);
    const numSteps = m?.guard_steps?.length || 1;
    const w = isPipeline ? 360 : isGuard ? 300 : isError ? 220 : nodeWidth;
    const h = isPipeline ? 75 + numSteps * 44 : isGuard ? 115 : isError ? 65 : nodeHeight;
    return {
      ...node,
      position: {
        x: (nodeWithPos ? nodeWithPos.x : 0) - w / 2,
        y: (nodeWithPos ? nodeWithPos.y : 0) - h / 2,
      },
    };
  });

  return { nodes: layoutedNodes, edges: initialEdges };
};

export const FlowCanvas: React.FC<FlowCanvasProps> = ({
  milestoneGraph,
  onSelectMilestone,
  selectedMilestoneId,
}) => {
  const [isLinearMode, setIsLinearMode] = useState(true);

  const safeMilestones = milestoneGraph?.milestones || [];
  const safeEdges = milestoneGraph?.edges || [];

  const { nodes: initialNodes, edges: initialEdges } = useMemo(
    () =>
      getLayoutedElements(
        safeMilestones,
        safeEdges,
        selectedMilestoneId,
        isLinearMode
      ),
    [safeMilestones, safeEdges, selectedMilestoneId, isLinearMode]
  );

  const [nodes, setNodes, onNodesChange] = useNodesState(initialNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(initialEdges);

  useEffect(() => {
    setNodes(initialNodes);
    setEdges(initialEdges);
  }, [initialNodes, initialEdges, setNodes, setEdges]);

  const onNodeClick = useCallback(
    (_: React.MouseEvent, node: Node) => {
      const milestone = safeMilestones.find((m) => m.id === node.id);
      if (milestone) {
        onSelectMilestone(milestone);
      }
    },
    [safeMilestones, onSelectMilestone]
  );

  return (
    <div style={{ width: '100%', height: '100%', position: 'relative' }}>
      {/* View Mode Switcher */}
      <div
        style={{
          position: 'absolute',
          top: 16,
          left: 16,
          zIndex: 10,
          display: 'flex',
          backgroundColor: '#0f172a',
          border: '1px solid #1e293b',
          borderRadius: 8,
          padding: 3,
          boxShadow: '0 4px 16px rgba(0, 0, 0, 0.4)',
        }}
      >
        <button
          onClick={() => setIsLinearMode(true)}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 6,
            padding: '6px 12px',
            backgroundColor: isLinearMode ? '#1e293b' : 'transparent',
            border: isLinearMode ? '1px solid #38bdf8' : 'none',
            borderRadius: 6,
            color: isLinearMode ? '#38bdf8' : '#94a3b8',
            fontSize: 12,
            fontWeight: 600,
            cursor: 'pointer',
            transition: 'all 0.15s ease',
          }}
          title="Align guards in a vertical spine with inline error exit badges"
        >
          <Zap size={14} color={isLinearMode ? '#38bdf8' : '#94a3b8'} />
          <span>Linear Spine (Option 1)</span>
        </button>

        <button
          onClick={() => setIsLinearMode(false)}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 6,
            padding: '6px 12px',
            backgroundColor: !isLinearMode ? '#1e293b' : 'transparent',
            border: !isLinearMode ? '1px solid #38bdf8' : 'none',
            borderRadius: 6,
            color: !isLinearMode ? '#38bdf8' : '#94a3b8',
            fontSize: 12,
            fontWeight: 600,
            cursor: 'pointer',
            transition: 'all 0.15s ease',
          }}
          title="Show explicit error nodes and branches for all error returns"
        >
          <GitFork size={14} color={!isLinearMode ? '#38bdf8' : '#94a3b8'} />
          <span>Full AST Tree</span>
        </button>
      </div>

      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        onNodesChange={onNodesChange}
        onEdgesChange={onEdgesChange}
        onNodeClick={onNodeClick}
        onPaneClick={() => onSelectMilestone(null)}
        fitView
        fitViewOptions={{ padding: 0.2 }}
        minZoom={0.2}
        maxZoom={1.8}
      >
        <Background color="#1e293b" gap={20} size={1} />
        <Controls />
        <MiniMap
          nodeColor={(n) => {
            if (n.type === 'guard' || n.type === 'guard_pipeline') return '#f59e0b';
            if (n.type === 'error_exit') return '#f43f5e';
            return '#6366f1';
          }}
          maskColor="rgba(10, 14, 23, 0.85)"
        />
      </ReactFlow>
    </div>
  );
};
