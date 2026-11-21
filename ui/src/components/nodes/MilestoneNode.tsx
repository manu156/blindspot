import React from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { Milestone } from '../../types';
import { ChevronRight, Zap, GitBranch, CornerDownLeft, Code2 } from 'lucide-react';

interface MilestoneNodeData extends Milestone {
  selected?: boolean;
  isExpanded?: boolean;
}

export const MilestoneNode: React.FC<NodeProps> = ({ data, selected }) => {
  const milestone = data as unknown as MilestoneNodeData;
  const isSideEffect = milestone.type === 'side_effect';
  const isReturn = milestone.label.startsWith('return');
  const isBranch = milestone.label.startsWith('if ');

  // Compute block label (e.g. "bb0 · L238")
  const bbName = milestone.id.replace('block_', 'bb');
  const linePart =
    milestone.code_lines && milestone.code_lines[0] > 0
      ? ` · L${milestone.code_lines[0]}`
      : '';
  const blockTag = `${bbName}${linePart}`;

  // Role category definition
  let roleIcon = <Code2 size={13} color="#818cf8" />;
  let roleLabel = 'Compute';
  let roleColor = '#818cf8';
  let roleBg = 'rgba(129, 140, 248, 0.12)';
  let accentBorder = '#6366f1';

  if (isReturn) {
    roleIcon = <CornerDownLeft size={13} color="#10b981" />;
    roleLabel = 'Return';
    roleColor = '#10b981';
    roleBg = 'rgba(16, 185, 129, 0.12)';
    accentBorder = '#10b981';
  } else if (isBranch) {
    roleIcon = <GitBranch size={13} color="#38bdf8" />;
    roleLabel = 'Branch';
    roleColor = '#38bdf8';
    roleBg = 'rgba(56, 189, 248, 0.12)';
    accentBorder = '#38bdf8';
  } else if (isSideEffect) {
    roleIcon = <Zap size={13} color="#34d399" />;
    roleLabel = 'Mutation';
    roleColor = '#34d399';
    roleBg = 'rgba(52, 211, 153, 0.12)';
    accentBorder = '#14b8a6';
  }

  // Format Go code title
  const renderGoTitle = () => {
    if (milestone.label.startsWith('if ')) {
      return (
        <span>
          <span style={{ color: '#c084fc', fontWeight: 700 }}>if </span>
          <span style={{ color: '#f8fafc' }}>{milestone.label.substring(3)}</span>
        </span>
      );
    }
    if (milestone.label.startsWith('return')) {
      const rest = milestone.label.substring(6);
      return (
        <span>
          <span style={{ color: '#34d399', fontWeight: 700 }}>return</span>
          <span style={{ color: '#f8fafc' }}>{rest}</span>
        </span>
      );
    }
    return <span>{milestone.label}</span>;
  };

  // Avoid showing duplicated summary if it is identical to label
  const isDuplicateSummary =
    !milestone.conditions_summary ||
    milestone.label === milestone.conditions_summary ||
    milestone.label === `if ${milestone.conditions_summary}` ||
    milestone.label.includes(milestone.conditions_summary);

  const pathCount = milestone.path_ids?.length || 0;

  return (
    <div
      style={{
        width: 290,
        backgroundColor: '#121927',
        borderRadius: 10,
        border: `1.5px solid ${selected ? '#38bdf8' : accentBorder}`,
        boxShadow: selected
          ? '0 0 20px rgba(56, 189, 248, 0.4)'
          : '0 4px 16px rgba(0, 0, 0, 0.45)',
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
          background: accentBorder,
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />

      {/* Header Row: Role Badge on Left, Block ID on Right */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          marginBottom: 8,
        }}
      >
        {/* Dynamic Contextual Badge */}
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 5,
            backgroundColor: roleBg,
            padding: '2px 7px',
            borderRadius: 5,
            border: `1px solid ${roleColor}40`,
          }}
        >
          {roleIcon}
          <span
            style={{
              fontSize: 10,
              fontWeight: 800,
              textTransform: 'uppercase',
              letterSpacing: '0.05em',
              color: roleColor,
            }}
          >
            {roleLabel}
          </span>
        </div>

        {/* Compiler Block Tag (e.g. bb0 · L238) */}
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

      {/* Main Title: Monospace Go Code Expression */}
      <div
        style={{
          fontSize: 13,
          fontWeight: 700,
          fontFamily: 'JetBrains Mono, monospace',
          color: '#f8fafc',
          marginBottom: 6,
          lineHeight: 1.4,
          wordBreak: 'break-word',
        }}
      >
        {renderGoTitle()}
      </div>

      {/* Context / Secondary Details (only when not duplicate) */}
      {!isDuplicateSummary && milestone.conditions_summary && (
        <div
          style={{
            fontSize: 11,
            color: '#94a3b8',
            marginBottom: 8,
            lineHeight: 1.4,
            display: 'flex',
            alignItems: 'flex-start',
            gap: 4,
            fontFamily: 'JetBrains Mono, monospace',
          }}
        >
          <span style={{ color: '#64748b' }}>↳</span>
          <span>{milestone.conditions_summary}</span>
        </div>
      )}

      {/* Footer: Path Info & Inspect link */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          borderTop: '1px solid #1e293b',
          paddingTop: 8,
          fontSize: 10,
          color: '#64748b',
          marginTop: 2,
        }}
      >
        {isReturn ? (
          <div style={{ display: 'flex', alignItems: 'center', gap: 5, color: '#10b981' }}>
            <span style={{ width: 6, height: 6, borderRadius: '50%', backgroundColor: '#10b981' }} />
            <span style={{ fontWeight: 600 }}>Terminal Exit</span>
          </div>
        ) : (
          <span>
            {pathCount} {pathCount === 1 ? 'path' : 'paths'}
          </span>
        )}

        <div style={{ display: 'flex', alignItems: 'center', gap: 2, color: '#38bdf8', fontWeight: 600 }}>
          <span>Inspect</span>
          <ChevronRight size={12} />
        </div>
      </div>

      <Handle
        type="source"
        position={Position.Bottom}
        style={{
          background: accentBorder,
          width: 8,
          height: 8,
          border: '2px solid #0f172a',
        }}
      />
    </div>
  );
};
