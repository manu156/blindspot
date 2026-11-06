import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { AlertTriangle } from 'lucide-react';

interface GhostNodeData {
  label: string;
  failureExit?: string;
  codeLines?: [number, number];
  selected?: boolean;
}

export const GhostNode: React.FC<NodeProps> = ({ data, selected }) => {
  const node = data as unknown as GhostNodeData;

  return (
    <div
      style={{
        width: 250,
        backgroundColor: '#1f1019',
        borderRadius: 8,
        border: `2px dashed ${selected ? '#38bdf8' : '#f43f5e'}`,
        boxShadow: selected
          ? '0 0 20px rgba(244, 63, 94, 0.5)'
          : '0 4px 12px rgba(0, 0, 0, 0.5)',
        padding: '10px 14px',
        color: '#f8fafc',
        cursor: 'pointer',
        position: 'relative',
      }}
    >
      <Handle
        type="target"
        position={Position.Left}
        style={{
          background: '#f43f5e',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 6 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <AlertTriangle size={14} color="#f43f5e" />
          <span
            style={{
              fontSize: 10,
              fontWeight: 800,
              textTransform: 'uppercase',
              letterSpacing: '0.06em',
              color: '#f43f5e',
            }}
          >
            Formally Proven Bug
          </span>
        </div>
        {node.codeLines && node.codeLines[0] > 0 && (
          <span
            style={{
              fontSize: 9,
              fontFamily: 'JetBrains Mono, monospace',
              color: '#fda4af',
              backgroundColor: 'rgba(244, 63, 94, 0.2)',
              padding: '1px 5px',
              borderRadius: 3,
              fontWeight: 700,
            }}
          >
            L{node.codeLines[0]}
          </span>
        )}
      </div>

      <div style={{ fontSize: 13, fontWeight: 700, color: '#fecdd3', marginBottom: 4 }}>
        {node.label || 'Unhandled Condition'}
      </div>

      <div
        style={{
          fontSize: 10,
          color: '#94a3b8',
          fontFamily: 'JetBrains Mono, monospace',
          overflow: 'hidden',
          textOverflow: 'ellipsis',
          whiteSpace: 'nowrap',
        }}
        title={node.failureExit || 'Z3 proved feasible input reaches this unhandled state'}
      >
        {node.failureExit || 'Z3 proved feasible input reaches this unhandled state'}
      </div>
    </div>
  );
};
