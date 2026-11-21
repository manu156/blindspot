import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { Milestone } from '../../types';
import { ShieldAlert, OctagonX, ArrowDown } from 'lucide-react';

interface GuardNodeData extends Milestone {
  selected?: boolean;
}

export const GuardNode: React.FC<NodeProps> = ({ data, selected }) => {
  const guard = data as unknown as GuardNodeData;

  const bbName = guard.id.replace('block_', 'bb');
  const linePart =
    guard.code_lines && guard.code_lines[0] > 0
      ? ` · L${guard.code_lines[0]}`
      : '';
  const blockTag = `${bbName}${linePart}`;

  const renderGuardTitle = () => {
    if (guard.label.startsWith('if ')) {
      return (
        <span>
          <span style={{ color: '#c084fc', fontWeight: 700 }}>if </span>
          <span style={{ color: '#f8fafc' }}>{guard.label.substring(3)}</span>
        </span>
      );
    }
    return <span>{guard.label}</span>;
  };

  return (
    <div
      style={{
        width: 300,
        backgroundColor: '#151b28',
        borderRadius: 10,
        border: `1.5px solid ${selected ? '#38bdf8' : '#f59e0b'}`,
        boxShadow: selected
          ? '0 0 20px rgba(56, 189, 248, 0.4)'
          : '0 4px 16px rgba(0, 0, 0, 0.35)',
        padding: '12px 14px',
        color: '#f8fafc',
        cursor: 'pointer',
        transition: 'all 0.15s ease',
        position: 'relative',
      }}
    >
      {/* Top entry handle */}
      <Handle
        type="target"
        position={Position.Top}
        style={{
          background: '#f59e0b',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />

      {/* Header */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8 }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 5,
            backgroundColor: 'rgba(245, 158, 11, 0.12)',
            padding: '2px 7px',
            borderRadius: 5,
            border: '1px solid rgba(245, 158, 11, 0.3)',
          }}
        >
          <ShieldAlert size={13} color="#f59e0b" />
          <span
            style={{
              fontSize: 10,
              fontWeight: 800,
              textTransform: 'uppercase',
              letterSpacing: '0.05em',
              color: '#f59e0b',
            }}
          >
            Guard
          </span>
        </div>
        <span
          style={{
            fontSize: 11,
            fontWeight: 600,
            color: '#94a3b8',
            fontFamily: 'JetBrains Mono, monospace',
            backgroundColor: '#0a0e17',
            padding: '2px 6px',
            borderRadius: 4,
            border: '1px solid #1e293b',
          }}
        >
          {blockTag}
        </span>
      </div>

      {/* Condition / Label */}
      <div
        style={{
          fontSize: 13,
          fontWeight: 700,
          fontFamily: 'JetBrains Mono, monospace',
          color: '#f8fafc',
          marginBottom: 8,
          lineHeight: 1.4,
          wordBreak: 'break-word',
        }}
      >
        {renderGuardTitle()}
      </div>

      {/* Inline Early Error Exit Pill */}
      {guard.failure_exit && (
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 6,
            fontSize: 11,
            color: '#fca5a5',
            backgroundColor: 'rgba(244, 63, 94, 0.12)',
            border: '1px solid rgba(244, 63, 94, 0.28)',
            padding: '4px 8px',
            borderRadius: 6,
            marginBottom: 8,
            fontFamily: 'JetBrains Mono, monospace',
          }}
        >
          <OctagonX size={12} color="#f43f5e" style={{ flexShrink: 0 }} />
          <span style={{ fontWeight: 700, color: '#f43f5e', fontSize: 10, textTransform: 'uppercase' }}>Exit:</span>
          <span
            style={{
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              color: '#fecdd3',
            }}
            title={guard.failure_exit}
          >
            {guard.failure_exit}
          </span>
        </div>
      )}

      {/* Footer: Line numbers & Straight Pass Indicator */}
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
          Lines {guard.code_lines[0]}
          {guard.code_lines[1] > 0 ? `–${guard.code_lines[1]}` : ''}
        </span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 4, color: '#10b981', fontWeight: 600 }}>
          <span>Pass</span>
          <ArrowDown size={11} color="#10b981" />
        </div>
      </div>

      {/* Success/fallthrough path goes straight down */}
      <Handle
        type="source"
        id="success"
        position={Position.Bottom}
        style={{
          background: '#10b981',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />

      {/* Fallback default handle for dagre */}
      <Handle
        type="source"
        position={Position.Bottom}
        style={{
          background: '#10b981',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
          opacity: 0,
        }}
      />

      {/* Error/bailout path exits to the right (used in expanded mode) */}
      <Handle
        type="source"
        id="error"
        position={Position.Right}
        style={{
          background: '#f43f5e',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />
    </div>
  );
};
