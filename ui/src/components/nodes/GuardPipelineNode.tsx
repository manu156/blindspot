import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { Milestone } from '../../types';
import { ShieldAlert, ArrowDown, CheckCircle2 } from 'lucide-react';

interface GuardPipelineNodeData extends Milestone {
  selected?: boolean;
}

export const GuardPipelineNode: React.FC<NodeProps> = ({ data, selected }) => {
  const node = data as unknown as GuardPipelineNodeData;
  const steps = node.guard_steps || [];

  return (
    <div
      style={{
        width: 360,
        backgroundColor: '#131b2e',
        borderRadius: 12,
        border: `1.5px solid ${selected ? '#38bdf8' : '#f59e0b'}`,
        boxShadow: selected
          ? '0 0 24px rgba(56, 189, 248, 0.45)'
          : '0 6px 20px rgba(0, 0, 0, 0.4)',
        padding: '14px 16px',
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
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 10 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <ShieldAlert size={16} color="#f59e0b" />
          <span
            style={{
              fontSize: 11,
              fontWeight: 800,
              textTransform: 'uppercase',
              letterSpacing: '0.06em',
              color: '#f59e0b',
            }}
          >
            Guards & Validation
          </span>
        </div>
        <span
          style={{
            fontSize: 10,
            fontWeight: 700,
            color: '#0f172a',
            backgroundColor: '#f59e0b',
            padding: '2px 8px',
            borderRadius: 10,
            fontFamily: 'JetBrains Mono, monospace',
          }}
        >
          {steps.length} CHECKS
        </span>
      </div>

      {/* Case Statements List */}
      <div style={{ display: 'flex', flexDirection: 'column', gap: 6, marginBottom: 10 }}>
        {steps.map((step, idx) => (
          <div
            key={step.id || idx}
            style={{
              backgroundColor: '#0c1322',
              border: '1px solid #1e293b',
              borderRadius: 6,
              padding: '6px 10px',
              fontFamily: 'JetBrains Mono, monospace',
              fontSize: 11,
              lineHeight: 1.4,
              transition: 'background-color 0.1s ease',
            }}
          >
            {/* Condition: case <cond> */}
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, overflow: 'hidden' }}>
                <span style={{ color: '#f59e0b', fontWeight: 700, fontSize: 10 }}>case</span>
                <span
                  style={{
                    color: '#38bdf8',
                    fontWeight: 600,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                  title={step.condition}
                >
                  {step.condition}
                </span>
              </div>
              {step.code_lines && step.code_lines[0] > 0 && (
                <span style={{ fontSize: 9, color: '#64748b', flexShrink: 0 }}>
                  L{step.code_lines[0]}
                </span>
              )}
            </div>

            {/* Error return: -> error */}
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 6,
                paddingLeft: 12,
                marginTop: 2,
                color: '#fca5a5',
              }}
            >
              <span style={{ color: '#f43f5e', fontSize: 11 }}>➔</span>
              <span
                style={{
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                  color: '#fecdd3',
                  fontSize: 10,
                }}
                title={step.failure_exit}
              >
                {step.failure_exit}
              </span>
            </div>
          </div>
        ))}
      </div>

      {/* Footer */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          borderTop: '1px solid #1e293b',
          paddingTop: 8,
          fontSize: 10,
          color: '#64748b',
        }}
      >
        <span>
          Lines {node.code_lines[0]}
          {node.code_lines[1] > 0 ? `–${node.code_lines[1]}` : ''}
        </span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 4, color: '#10b981', fontWeight: 700 }}>
          <CheckCircle2 size={12} color="#10b981" />
          <span>All Pass</span>
          <ArrowDown size={11} color="#10b981" />
        </div>
      </div>

      {/* Bottom Success Handle */}
      <Handle
        type="source"
        position={Position.Bottom}
        style={{
          background: '#10b981',
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />
    </div>
  );
};
