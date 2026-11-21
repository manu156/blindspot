import React, { useState, useEffect, useRef, useMemo, useCallback } from 'react';
import { Milestone, BlindspotIssue, SourceResponse } from '../types';
import {
  PanelLeftClose,
  PanelLeftOpen,
  Code2,
  AlertTriangle,
  Focus,
  Copy,
  Check,
  FileCode2,
  RefreshCw,
  Search,
  X,
} from 'lucide-react';

interface CodeSidebarProps {
  isOpen: boolean;
  onToggle: () => void;
  filePath: string;
  functionName: string;
  functionRange?: [number, number];
  selectedMilestone: Milestone | null;
  allMilestones?: Milestone[];
  blindspots?: BlindspotIssue[];
  onSelectMilestone?: (milestone: Milestone) => void;
}

// Tokenize a single line of Go source code into styled spans
function renderGoLine(line: string): React.ReactNode {
  if (!line) return <span>&nbsp;</span>;

  // Comment check
  const commentIdx = line.indexOf('//');
  let codePart = line;
  let commentPart = '';
  if (commentIdx !== -1) {
    codePart = line.substring(0, commentIdx);
    commentPart = line.substring(commentIdx);
  }

  const tokenRegex =
    /("(?:\\.|[^"\\])*"|`[^`]*`|'\\?.'|\b(?:func|return|if|else|for|range|switch|case|default|var|const|type|struct|interface|package|import|defer|go|select)\b|\b(?:nil|true|false)\b|\b(?:make|new|append|len|cap|delete|panic|recover)\b|\b(?:string|int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|byte|rune|bool|error|any)\b|\b\d+(?:\.\d+)?\b|\b[A-Z][a-zA-Z0-9_]*\b|[a-z_][a-zA-Z0-9_]*|[^\s\w]+|\s+)/g;

  const elements: React.ReactNode[] = [];
  let match: RegExpExecArray | null;
  let key = 0;

  while ((match = tokenRegex.exec(codePart)) !== null) {
    const text = match[0];
    let color = '#cbd5e1'; // default text
    let fontWeight: number | string = 'normal';

    if (
      /^\b(?:func|return|if|else|for|range|switch|case|default|var|const|type|struct|interface|package|import|defer|go|select)\b$/.test(
        text
      )
    ) {
      color = '#c084fc'; // Purple for keywords
      fontWeight = 600;
    } else if (/^\b(?:nil|true|false)\b$/.test(text)) {
      color = '#f43f5e'; // Rose for nil/bool literals
      fontWeight = 600;
    } else if (/^\b(?:make|new|append|len|cap|delete|panic|recover)\b$/.test(text)) {
      color = '#38bdf8'; // Sky blue for builtins
    } else if (
      /^\b(?:string|int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|byte|rune|bool|error|any)\b$/.test(
        text
      )
    ) {
      color = '#fbbf24'; // Amber for standard types
    } else if (/^"(?:\\.|[^"\\])*"|`[^`]*`|'\\?.'$/.test(text)) {
      color = '#34d399'; // Emerald for strings
    } else if (/^\d+(?:\.\d+)?$/.test(text)) {
      color = '#fb923c'; // Orange for numbers
    } else if (/^[A-Z][a-zA-Z0-9_]*$/.test(text)) {
      color = '#67e8f9'; // Cyan for Capitalized Identifiers / Types
    }

    elements.push(
      <span key={key++} style={{ color, fontWeight }}>
        {text}
      </span>
    );
  }

  if (commentPart) {
    elements.push(
      <span key={key++} style={{ color: '#64748b', fontStyle: 'italic' }}>
        {commentPart}
      </span>
    );
  }

  return elements.length > 0 ? elements : <span>{line}</span>;
}

export const CodeSidebar: React.FC<CodeSidebarProps> = ({
  isOpen,
  onToggle,
  filePath,
  functionName,
  functionRange,
  selectedMilestone,
  allMilestones = [],
  blindspots = [],
  onSelectMilestone,
}) => {
  const [sourceData, setSourceData] = useState<SourceResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [width, setWidth] = useState(420);
  const [isResizing, setIsResizing] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [showSearch, setShowSearch] = useState(false);

  const listContainerRef = useRef<HTMLDivElement>(null);
  const lineRefs = useRef<Map<number, HTMLDivElement>>(new Map());

  // Defect map: lineNumber -> BlindspotIssue[]
  const defectsByLine = useMemo(() => {
    const map = new Map<number, BlindspotIssue[]>();
    for (const b of blindspots) {
      if (b.line > 0) {
        const list = map.get(b.line) || [];
        list.push(b);
        map.set(b.line, list);
      }
    }
    return map;
  }, [blindspots]);

  // Milestone lookup by line number
  const milestoneByLine = useMemo(() => {
    const map = new Map<number, Milestone>();
    for (const m of allMilestones) {
      if (m.code_lines && m.code_lines[0] > 0 && m.code_lines[1] >= m.code_lines[0]) {
        for (let l = m.code_lines[0]; l <= m.code_lines[1]; l++) {
          if (!map.has(l)) {
            map.set(l, m);
          }
        }
      }
    }
    return map;
  }, [allMilestones]);

  // Fetch file source whenever filePath changes
  useEffect(() => {
    if (!filePath) return;
    let isCancelled = false;

    const fetchSource = async () => {
      try {
        setLoading(true);
        setError(null);
        const res = await fetch(`/api/source?file=${encodeURIComponent(filePath)}`);
        if (!res.ok) {
          throw new Error(`Failed to load source (${res.statusText})`);
        }
        const data: SourceResponse = await res.json();
        if (!isCancelled) {
          setSourceData(data);
        }
      } catch (err: any) {
        if (!isCancelled) {
          setError(err.message || 'Unable to load file source');
        }
      } finally {
        if (!isCancelled) {
          setLoading(false);
        }
      }
    };

    fetchSource();
    return () => {
      isCancelled = true;
    };
  }, [filePath]);

  // Smoothly scroll to the active milestone code line
  useEffect(() => {
    if (!isOpen || !selectedMilestone || !selectedMilestone.code_lines) return;

    const targetLine = selectedMilestone.code_lines[0];
    if (targetLine > 0) {
      // Small timeout to allow DOM layout
      const timer = setTimeout(() => {
        const el = lineRefs.current.get(targetLine);
        if (el && listContainerRef.current) {
          el.scrollIntoView({ behavior: 'smooth', block: 'center' });
        }
      }, 50);
      return () => clearTimeout(timer);
    }
  }, [selectedMilestone, isOpen]);

  // Jump to function start
  const handleFocusFunction = useCallback(() => {
    if (!functionRange || functionRange[0] <= 0) return;
    const el = lineRefs.current.get(functionRange[0]);
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, [functionRange]);

  // Copy file path to clipboard
  const handleCopyPath = () => {
    if (!filePath) return;
    navigator.clipboard.writeText(filePath);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  // Resize handling
  const startResizing = useCallback((e: React.MouseEvent) => {
    e.preventDefault();
    setIsResizing(true);
  }, []);

  useEffect(() => {
    if (!isResizing) return;

    const handleMouseMove = (e: MouseEvent) => {
      const newWidth = Math.max(300, Math.min(800, e.clientX));
      setWidth(newWidth);
    };

    const handleMouseUp = () => {
      setIsResizing(false);
    };

    window.addEventListener('mousemove', handleMouseMove);
    window.addEventListener('mouseup', handleMouseUp);
    return () => {
      window.removeEventListener('mousemove', handleMouseMove);
      window.removeEventListener('mouseup', handleMouseUp);
    };
  }, [isResizing]);

  // Basename for display
  const fileName = useMemo(() => {
    if (!filePath) return '';
    const parts = filePath.split('/');
    return parts[parts.length - 1];
  }, [filePath]);

  // If collapsed, render sleek collapsible toggle rail
  if (!isOpen) {
    return (
      <div
        style={{
          width: 40,
          height: '100%',
          backgroundColor: '#0a0e17',
          borderRight: '1px solid #1e293b',
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          paddingTop: 12,
          gap: 16,
          zIndex: 30,
          flexShrink: 0,
        }}
      >
        <button
          onClick={onToggle}
          title="Expand Source Code (Cmd+B)"
          style={{
            width: 32,
            height: 32,
            borderRadius: 6,
            backgroundColor: '#141e33',
            border: '1px solid #1e293b',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            color: '#38bdf8',
            cursor: 'pointer',
            transition: 'all 0.15s ease',
          }}
          onMouseEnter={(e) => {
            e.currentTarget.style.backgroundColor = '#1e293b';
            e.currentTarget.style.borderColor = '#38bdf8';
          }}
          onMouseLeave={(e) => {
            e.currentTarget.style.backgroundColor = '#141e33';
            e.currentTarget.style.borderColor = '#1e293b';
          }}
        >
          <PanelLeftOpen size={16} />
        </button>

        <div
          onClick={onToggle}
          style={{
            writingMode: 'vertical-rl',
            transform: 'rotate(180deg)',
            color: '#64748b',
            fontSize: 11,
            fontWeight: 700,
            letterSpacing: '0.08em',
            textTransform: 'uppercase',
            cursor: 'pointer',
            display: 'flex',
            alignItems: 'center',
            gap: 6,
          }}
        >
          <Code2 size={13} color="#38bdf8" />
          <span>Source Code</span>
        </div>
      </div>
    );
  }

  const selectedRange = selectedMilestone?.code_lines;

  return (
    <div
      style={{
        width,
        height: '100%',
        backgroundColor: '#0a0e17',
        borderRight: '1px solid #1e293b',
        display: 'flex',
        flexDirection: 'column',
        position: 'relative',
        zIndex: 30,
        flexShrink: 0,
        userSelect: isResizing ? 'none' : 'auto',
      }}
    >
      {/* Sidebar Header */}
      <div
        style={{
          height: 48,
          backgroundColor: '#0f172a',
          borderBottom: '1px solid #1e293b',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '0 12px',
          flexShrink: 0,
        }}
      >
        {/* Left: File name & collapse button */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0, overflow: 'hidden' }}>
          <button
            onClick={onToggle}
            title="Collapse Source Code (Cmd+B)"
            style={{
              padding: 4,
              borderRadius: 4,
              backgroundColor: 'transparent',
              border: 'none',
              color: '#64748b',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
            onMouseEnter={(e) => (e.currentTarget.style.color = '#f8fafc')}
            onMouseLeave={(e) => (e.currentTarget.style.color = '#64748b')}
          >
            <PanelLeftClose size={16} />
          </button>

          <FileCode2 size={15} color="#38bdf8" style={{ flexShrink: 0 }} />

          <span
            title={filePath}
            style={{
              fontSize: 13,
              fontWeight: 700,
              color: '#f8fafc',
              whiteSpace: 'nowrap',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              fontFamily: 'JetBrains Mono, monospace',
            }}
          >
            {fileName || 'Source Code'}
          </span>

          {sourceData && (
            <span
              style={{
                fontSize: 11,
                color: '#64748b',
                backgroundColor: '#1e293b',
                padding: '1px 6px',
                borderRadius: 4,
                flexShrink: 0,
              }}
            >
              {sourceData.total} lines
            </span>
          )}
        </div>

        {/* Right: Actions */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 4, flexShrink: 0 }}>
          {functionRange && functionRange[0] > 0 && (
            <button
              onClick={handleFocusFunction}
              title={`Jump to function ${functionName} (L${functionRange[0]}-L${functionRange[1]})`}
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 4,
                padding: '4px 8px',
                borderRadius: 4,
                backgroundColor: '#141e33',
                border: '1px solid #1e293b',
                color: '#38bdf8',
                fontSize: 11,
                fontWeight: 600,
                cursor: 'pointer',
              }}
              onMouseEnter={(e) => (e.currentTarget.style.borderColor = '#38bdf8')}
              onMouseLeave={(e) => (e.currentTarget.style.borderColor = '#1e293b')}
            >
              <Focus size={12} />
              <span>Func L{functionRange[0]}</span>
            </button>
          )}

          <button
            onClick={() => setShowSearch((prev) => !prev)}
            title="Search in file"
            style={{
              padding: 5,
              borderRadius: 4,
              backgroundColor: showSearch ? '#1e293b' : 'transparent',
              border: showSearch ? '1px solid #38bdf8' : 'none',
              color: showSearch ? '#38bdf8' : '#64748b',
              cursor: 'pointer',
            }}
            onMouseEnter={(e) => (e.currentTarget.style.color = showSearch ? '#38bdf8' : '#f8fafc')}
            onMouseLeave={(e) => (e.currentTarget.style.color = showSearch ? '#38bdf8' : '#64748b')}
          >
            <Search size={14} />
          </button>

          <button
            onClick={handleCopyPath}
            title={copied ? 'Path copied!' : 'Copy absolute path'}
            style={{
              padding: 5,
              borderRadius: 4,
              backgroundColor: 'transparent',
              border: 'none',
              color: copied ? '#10b981' : '#64748b',
              cursor: 'pointer',
            }}
            onMouseEnter={(e) => (e.currentTarget.style.color = '#f8fafc')}
            onMouseLeave={(e) => (e.currentTarget.style.color = copied ? '#10b981' : '#64748b')}
          >
            {copied ? <Check size={14} /> : <Copy size={14} />}
          </button>
        </div>
      </div>

      {/* Optional Search Bar */}
      {showSearch && (
        <div
          style={{
            padding: '6px 12px',
            backgroundColor: '#0f172a',
            borderBottom: '1px solid #1e293b',
            display: 'flex',
            alignItems: 'center',
            gap: 8,
          }}
        >
          <Search size={13} color="#64748b" />
          <input
            type="text"
            placeholder="Search in file..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            autoFocus
            style={{
              flex: 1,
              backgroundColor: '#141e33',
              border: '1px solid #1e293b',
              borderRadius: 4,
              padding: '3px 8px',
              color: '#f8fafc',
              fontSize: 12,
              fontFamily: 'JetBrains Mono, monospace',
              outline: 'none',
            }}
          />
          {searchQuery && (
            <button
              onClick={() => setSearchQuery('')}
              style={{
                backgroundColor: 'transparent',
                border: 'none',
                color: '#64748b',
                cursor: 'pointer',
                display: 'flex',
                alignItems: 'center',
              }}
            >
              <X size={13} />
            </button>
          )}
        </div>
      )}

      {/* Function and Selection Context Bar */}
      <div
        style={{
          padding: '6px 12px',
          backgroundColor: '#0a0e17',
          borderBottom: '1px solid #1e293b',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          fontSize: 11,
          color: '#94a3b8',
          flexShrink: 0,
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 6, overflow: 'hidden' }}>
          <span style={{ color: '#c084fc', fontWeight: 600 }}>func</span>
          <span
            style={{
              fontWeight: 700,
              color: '#f8fafc',
              fontFamily: 'JetBrains Mono, monospace',
              whiteSpace: 'nowrap',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
            }}
          >
            {functionName}
          </span>
          {functionRange && functionRange[0] > 0 && (
            <span style={{ color: '#64748b' }}>
              ({functionRange[0]}–{functionRange[1]})
            </span>
          )}
        </div>

        {selectedMilestone && selectedRange && selectedRange[0] > 0 && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 4,
              backgroundColor: 'rgba(56, 189, 248, 0.1)',
              padding: '2px 6px',
              borderRadius: 4,
              color: '#38bdf8',
              fontWeight: 600,
              flexShrink: 0,
            }}
          >
            <span>Milestone: L{selectedRange[0]}–L{selectedRange[1]}</span>
          </div>
        )}
      </div>

      {/* Code Viewer Body */}
      <div
        ref={listContainerRef}
        style={{
          flex: 1,
          overflowY: 'auto',
          overflowX: 'auto',
          backgroundColor: '#070a11',
          fontFamily: 'JetBrains Mono, Menlo, Monaco, Consolas, monospace',
          fontSize: 12,
          lineHeight: '20px',
        }}
      >
        {loading ? (
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: 'center',
              height: '100%',
              gap: 12,
              color: '#64748b',
            }}
          >
            <RefreshCw size={20} color="#38bdf8" style={{ animation: 'spin 1s linear infinite' }} />
            <span>Loading source code...</span>
          </div>
        ) : error ? (
          <div
            style={{
              padding: 24,
              color: '#f87171',
              display: 'flex',
              flexDirection: 'column',
              gap: 8,
              fontSize: 13,
            }}
          >
            <div style={{ fontWeight: 700 }}>Unable to read source file</div>
            <div style={{ color: '#94a3b8', fontSize: 12 }}>{error}</div>
            <div style={{ color: '#64748b', fontSize: 11, marginTop: 8 }}>
              Target: <span style={{ color: '#cbd5e1' }}>{filePath}</span>
            </div>
          </div>
        ) : sourceData ? (
          <div style={{ minWidth: 'max-content', paddingBottom: 32 }}>
            {sourceData.lines.map((lineText, idx) => {
              const lineNum = idx + 1;
              const isSelectedMilestone =
                Boolean(selectedRange &&
                selectedRange[0] > 0 &&
                lineNum >= selectedRange[0] &&
                lineNum <= selectedRange[1]);

              const isFunctionScope =
                Boolean(functionRange &&
                functionRange[0] > 0 &&
                lineNum >= functionRange[0] &&
                lineNum <= functionRange[1]);

              const defects = defectsByLine.get(lineNum);
              const hasDefect = defects && defects.length > 0;
              const hasProvenDefect = defects && defects.some((d) => d.confidence === 'proven');

              // Associated milestone for line click
              const lineMilestone = milestoneByLine.get(lineNum);

              const isSearchMatch =
                Boolean(searchQuery.trim() &&
                lineText.toLowerCase().includes(searchQuery.trim().toLowerCase()));

              let bgColor = 'transparent';
              if (isSelectedMilestone) {
                bgColor = 'rgba(56, 189, 248, 0.12)';
              } else if (hasDefect) {
                bgColor = hasProvenDefect ? 'rgba(244, 63, 94, 0.12)' : 'rgba(245, 158, 11, 0.1)';
              } else if (isSearchMatch) {
                bgColor = 'rgba(234, 179, 8, 0.15)';
              } else if (isFunctionScope) {
                bgColor = 'rgba(255, 255, 255, 0.015)';
              }

              return (
                <div
                  key={lineNum}
                  ref={(el) => {
                    if (el) {
                      lineRefs.current.set(lineNum, el);
                    } else {
                      lineRefs.current.delete(lineNum);
                    }
                  }}
                  onClick={() => {
                    if (lineMilestone && onSelectMilestone) {
                      onSelectMilestone(lineMilestone);
                    }
                  }}
                  style={{
                    display: 'flex',
                    alignItems: 'stretch',
                    backgroundColor: bgColor,
                    borderLeft: isSelectedMilestone
                      ? '3px solid #38bdf8'
                      : hasDefect
                      ? hasProvenDefect
                        ? '3px solid #f43f5e'
                        : '3px solid #f59e0b'
                      : '3px solid transparent',
                    cursor: lineMilestone ? 'pointer' : 'default',
                    transition: 'background-color 0.1s ease',
                  }}
                  title={
                    hasDefect
                      ? `⚠️ Line ${lineNum}: ${defects.map((d) => `[${d.confidence.toUpperCase()}] ${d.title}`).join(' | ')}`
                      : lineMilestone
                      ? `Click to view milestone: ${lineMilestone.label}`
                      : undefined
                  }
                  onMouseEnter={(e) => {
                    if (!isSelectedMilestone && !hasDefect) {
                      e.currentTarget.style.backgroundColor = 'rgba(255, 255, 255, 0.04)';
                    }
                  }}
                  onMouseLeave={(e) => {
                    if (!isSelectedMilestone && !hasDefect) {
                      e.currentTarget.style.backgroundColor = bgColor;
                    }
                  }}
                >
                  {/* Gutter: Line Number + Defect Badge */}
                  <div
                    style={{
                      width: 56,
                      flexShrink: 0,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'flex-end',
                      paddingRight: 10,
                      paddingLeft: 4,
                      color: isSelectedMilestone
                        ? '#38bdf8'
                        : hasDefect
                        ? hasProvenDefect
                          ? '#f87171'
                          : '#fbbf24'
                        : isFunctionScope
                        ? '#64748b'
                        : '#334155',
                      fontWeight: isSelectedMilestone || hasDefect ? 700 : 400,
                      userSelect: 'none',
                      gap: 4,
                    }}
                  >
                    {hasDefect && (
                      <span title={defects.map((d) => d.title).join('\n')}>
                        <AlertTriangle
                          size={11}
                          color={hasProvenDefect ? '#f43f5e' : '#f59e0b'}
                          style={{ flexShrink: 0 }}
                        />
                      </span>
                    )}
                    <span>{lineNum}</span>
                  </div>

                  {/* Code Line */}
                  <div
                    style={{
                      paddingLeft: 8,
                      paddingRight: 16,
                      whiteSpace: 'pre',
                      color: '#cbd5e1',
                      flex: 1,
                    }}
                  >
                    {renderGoLine(lineText)}
                  </div>
                </div>
              );
            })}
          </div>
        ) : null}
      </div>

      {/* Resize Handle */}
      <div
        onMouseDown={startResizing}
        onDoubleClick={() => setWidth(420)}
        title="Drag to resize, double-click to reset"
        style={{
          position: 'absolute',
          top: 0,
          right: -3,
          width: 6,
          height: '100%',
          cursor: 'col-resize',
          zIndex: 40,
          backgroundColor: isResizing ? '#38bdf8' : 'transparent',
          transition: 'background-color 0.15s ease',
        }}
        onMouseEnter={(e) => {
          if (!isResizing) e.currentTarget.style.backgroundColor = 'rgba(56, 189, 248, 0.4)';
        }}
        onMouseLeave={(e) => {
          if (!isResizing) e.currentTarget.style.backgroundColor = 'transparent';
        }}
      />
    </div>
  );
};
