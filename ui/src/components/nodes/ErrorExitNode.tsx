import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { OctagonX } from 'lucide-react';

interface ErrorExitNodeData {
  id?: string;
  label: string;
  exitCode?: string;
  code_lines?: [number, number];
  selected?: boolean;
}

export const ErrorExitNode: React.FC<NodeProps> = ({ data, selected }) => {
  const node = data as unknown as ErrorExitNodeData;

  const bbName = node.id ? node.id.replace('block_', 'bb') : '';
  const linePart =
    node.code_lines && node.code_lines[0] > 0
      ? ` · L${node.code_lines[0]}`
      : '';
  const blockTag = bbName ? `${bbName}${linePart}` : '';

  const renderTitle = () => {
    const text = node.label || 'Early Return / Error';
    if (text.startsWith('return')) {
      return (
        <span>
          <span style={{ color: '#f87171', fontWeight: 700 }}>return</span>
          <span style={{ color: '#fecdd3' }}>{text.substring(6)}</span>
        </span>
      );
    }
    return <span>{text}</span>;
  };

  return (
    <div
      style={{
        width: 230,
        backgroundColor: '#1f131a',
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

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 6 }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 5,
            backgroundColor: 'rgba(244, 63, 94, 0.12)',
            padding: '2px 6px',
            borderRadius: 4,
            border: '1px solid rgba(244, 63, 94, 0.3)',
          }}
        >
          <OctagonX size={12} color="#f43f5e" />
          <span
            style={{
              fontSize: 10,
              fontWeight: 800,
              textTransform: 'uppercase',
              letterSpacing: '0.05em',
              color: '#f43f5e',
            }}
          >
            Error Exit
          </span>
        </div>

        {blockTag && (
          <span
            style={{
              fontSize: 11,
              fontWeight: 600,
              color: '#94a3b8',
              fontFamily: 'JetBrains Mono, monospace',
              backgroundColor: '#0a0e17',
              padding: '1px 5px',
              borderRadius: 4,
              border: '1px solid #1e293b',
            }}
          >
            {blockTag}
          </span>
        )}
      </div>

      <div
        style={{
          fontSize: 12,
          fontWeight: 700,
          fontFamily: 'JetBrains Mono, monospace',
          color: '#fecdd3',
          lineHeight: 1.4,
          wordBreak: 'break-word',
        }}
      >
        {renderTitle()}
      </div>
    </div>
  );
};
