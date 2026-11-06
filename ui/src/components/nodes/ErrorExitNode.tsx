import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { OctagonX } from 'lucide-react';

interface ErrorExitNodeData {
  label: string;
  exitCode?: string;
  selected?: boolean;
}

export const ErrorExitNode: React.FC<NodeProps> = ({ data, selected }) => {
  const node = data as unknown as ErrorExitNodeData;

  return (
    <div
      style={{
        width: 220,
        backgroundColor: '#26121b',
        borderRadius: 8,
        border: `1.5px solid ${selected ? '#38bdf8' : '#f43f5e'}`,
        boxShadow: selected
          ? '0 0 16px rgba(244, 63, 94, 0.4)'
          : '0 2px 8px rgba(0, 0, 0, 0.4)',
        padding: '10px 12px',
        color: '#f8fafc',
        cursor: 'pointer',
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

      <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 4 }}>
        <OctagonX size={14} color="#f43f5e" />
        <span
          style={{
            fontSize: 10,
            fontWeight: 700,
            textTransform: 'uppercase',
            letterSpacing: '0.05em',
            color: '#f43f5e',
          }}
        >
          Error Exit
        </span>
      </div>

      <div style={{ fontSize: 13, fontWeight: 600, color: '#fecdd3' }}>
        {node.label || 'Early Return / Error'}
      </div>
    </div>
  );
};
