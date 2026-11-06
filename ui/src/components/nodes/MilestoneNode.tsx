import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { Milestone } from '../../types';
import { Layers, ChevronRight, Zap } from 'lucide-react';

interface MilestoneNodeData extends Milestone {
  selected?: boolean;
  isExpanded?: boolean;
}

export const MilestoneNode: React.FC<NodeProps> = ({ data, selected }) => {
  const milestone = data as unknown as MilestoneNodeData;
  const isSideEffect = milestone.type === 'side_effect';

  return (
    <div
      style={{
        width: 280,
        backgroundColor: '#141e33',
        borderRadius: 10,
        border: `1.5px solid ${selected ? '#38bdf8' : isSideEffect ? '#10b981' : '#6366f1'}`,
        boxShadow: selected
          ? '0 0 20px rgba(56, 189, 248, 0.35)'
          : '0 4px 16px rgba(0, 0, 0, 0.4)',
        padding: '12px 14px',
        color: '#f8fafc',
        cursor: 'pointer',
        transition: 'all 0.15s ease',
      }}
    >
      <Handle
        type="target"
        position={Position.Top}
        style={{
          background: isSideEffect ? '#10b981' : '#6366f1',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 6 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          {isSideEffect ? (
            <Zap size={14} color="#10b981" />
          ) : (
            <Layers size={14} color="#818cf8" />
          )}
          <span
            style={{
              fontSize: 10,
              fontWeight: 700,
              textTransform: 'uppercase',
              letterSpacing: '0.05em',
              color: isSideEffect ? '#10b981' : '#818cf8',
            }}
          >
            {isSideEffect ? 'Side Effect' : 'Milestone'}
          </span>
        </div>
        <span
          style={{
            fontSize: 11,
            color: '#64748b',
            fontFamily: 'JetBrains Mono, monospace',
          }}
        >
          {milestone.id}
        </span>
      </div>

      <div style={{ fontSize: 14, fontWeight: 700, color: '#f8fafc', marginBottom: 6 }}>
        {milestone.label}
      </div>

      {milestone.conditions_summary && (
        <div
          style={{
            fontSize: 11,
            color: '#94a3b8',
            marginBottom: 8,
            lineHeight: 1.4,
          }}
        >
          {milestone.conditions_summary}
        </div>
      )}

      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          borderTop: '1px solid #1e293b',
          paddingTop: 6,
          fontSize: 10,
          color: '#64748b',
        }}
      >
        <span>
          Lines {milestone.code_lines[0]}
          {milestone.code_lines[1] > 0 ? `–${milestone.code_lines[1]}` : ''}
        </span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 2, color: '#38bdf8' }}>
          <span>Inspect</span>
          <ChevronRight size={12} />
        </div>
      </div>

      <Handle
        type="source"
        position={Position.Bottom}
        style={{
          background: isSideEffect ? '#10b981' : '#6366f1',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />
    </div>
  );
};
