import React, { useState, useEffect, useRef } from 'react';
import { EntryPoint } from '../types';
import { Search, Globe, Terminal, Package, Zap, ShieldAlert, ShieldCheck, X } from 'lucide-react';

interface CommandPaletteProps {
  isOpen: boolean;
  onClose: () => void;
  entryPoints: EntryPoint[];
  onSelect: (ep: EntryPoint) => void;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  isOpen,
  onClose,
  entryPoints,
  onSelect,
}) => {
  const [query, setQuery] = useState('');
  const [selectedIndex, setSelectedIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (isOpen) {
      setQuery('');
      setSelectedIndex(0);
      setTimeout(() => inputRef.current?.focus(), 50);
    }
  }, [isOpen]);

  const filtered = (entryPoints || []).filter((ep) => {
    const q = query.toLowerCase();
    const matchesName = ep.name.toLowerCase().includes(q);
    const matchesFile = ep.file.toLowerCase().includes(q);
    const matchesCategory = ep.category.toLowerCase().includes(q);
    const matchesRoute =
      ep.route_info &&
      (ep.route_info.path.toLowerCase().includes(q) ||
        ep.route_info.method.toLowerCase().includes(q));
    const matchesDefect =
      ep.blindspots &&
      ep.blindspots.top_issues?.some(
        (issue) =>
          issue.title.toLowerCase().includes(q) ||
          issue.type.toLowerCase().includes(q)
      );

    return matchesName || matchesFile || matchesCategory || matchesRoute || matchesDefect;
  });

  useEffect(() => {
    setSelectedIndex(0);
  }, [query]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setSelectedIndex((prev) => (prev < filtered.length - 1 ? prev + 1 : prev));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setSelectedIndex((prev) => (prev > 0 ? prev - 1 : 0));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (filtered[selectedIndex]) {
        onSelect(filtered[selectedIndex]);
        onClose();
      }
    } else if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  };

  if (!isOpen) return null;

  const getCategoryIcon = (category: string) => {
    switch (category) {
      case 'route':
        return <Globe size={15} color="#38bdf8" />;
      case 'cli':
        return <Terminal size={15} color="#a855f7" />;
      case 'worker':
        return <Zap size={15} color="#f59e0b" />;
      default:
        return <Package size={15} color="#10b981" />;
    }
  };

  return (
    <div
      onClick={onClose}
      style={{
        position: 'fixed',
        inset: 0,
        backgroundColor: 'rgba(5, 8, 15, 0.75)',
        backdropFilter: 'blur(8px)',
        zIndex: 100,
        display: 'flex',
        alignItems: 'flex-start',
        justifyContent: 'center',
        paddingTop: '12vh',
      }}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        style={{
          width: '90%',
          maxWidth: 640,
          backgroundColor: '#0f172a',
          border: '1px solid #1e293b',
          borderRadius: 12,
          boxShadow: '0 25px 50px -12px rgba(0, 0, 0, 0.7), 0 0 20px rgba(56, 189, 248, 0.1)',
          overflow: 'hidden',
          display: 'flex',
          flexDirection: 'column',
          maxHeight: '70vh',
        }}
      >
        {/* Search Input Bar */}
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            padding: '14px 18px',
            borderBottom: '1px solid #1e293b',
            gap: 12,
            backgroundColor: '#141e33',
          }}
        >
          <Search size={18} color="#94a3b8" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Jump to API route, CLI command, or function... (e.g. 'checkout', 'POST')"
            style={{
              flex: 1,
              backgroundColor: 'transparent',
              border: 'none',
              outline: 'none',
              color: '#f8fafc',
              fontSize: 15,
              fontFamily: 'inherit',
            }}
          />
          {query && (
            <button
              onClick={() => setQuery('')}
              style={{
                background: 'none',
                border: 'none',
                color: '#64748b',
                cursor: 'pointer',
                padding: 4,
                display: 'flex',
              }}
            >
              <X size={16} />
            </button>
          )}
          <span
            style={{
              fontSize: 11,
              padding: '2px 6px',
              borderRadius: 4,
              backgroundColor: '#1e293b',
              color: '#94a3b8',
              fontFamily: 'monospace',
            }}
          >
            ESC
          </span>
        </div>

        {/* Results List */}
        <div
          style={{
            flex: 1,
            overflowY: 'auto',
            padding: '8px 0',
          }}
        >
          {filtered.length === 0 ? (
            <div
              style={{
                padding: '32px 20px',
                textAlign: 'center',
                color: '#64748b',
                fontSize: 14,
              }}
            >
              No matching entry points found for "{query}"
            </div>
          ) : (
            filtered.map((ep, idx) => {
              const isSelected = idx === selectedIndex;
              const hasProven = ep.blindspots && ep.blindspots.proven > 0;
              const hasPotential = ep.blindspots && ep.blindspots.potential > 0;

              return (
                <div
                  key={ep.id}
                  onClick={() => {
                    onSelect(ep);
                    onClose();
                  }}
                  onMouseEnter={() => setSelectedIndex(idx)}
                  style={{
                    padding: '10px 18px',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    cursor: 'pointer',
                    backgroundColor: isSelected ? '#1e293b' : 'transparent',
                    borderLeft: isSelected ? '3px solid #38bdf8' : '3px solid transparent',
                    transition: 'background-color 0.1s ease',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12, minWidth: 0 }}>
                    <div
                      style={{
                        padding: 6,
                        borderRadius: 6,
                        backgroundColor: '#0a0e17',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                      }}
                    >
                      {getCategoryIcon(ep.category)}
                    </div>

                    <div style={{ minWidth: 0 }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span
                          style={{
                            fontWeight: 600,
                            fontSize: 14,
                            color: isSelected ? '#38bdf8' : '#f8fafc',
                            fontFamily: 'JetBrains Mono, monospace',
                          }}
                        >
                          {ep.name}
                        </span>

                        {ep.route_info && (
                          <span
                            style={{
                              fontSize: 11,
                              padding: '1px 6px',
                              borderRadius: 4,
                              backgroundColor: '#0369a1',
                              color: '#e0f2fe',
                              fontFamily: 'monospace',
                              fontWeight: 600,
                            }}
                          >
                            {ep.route_info.method} {ep.route_info.path}
                          </span>
                        )}
                      </div>

                      <div
                        style={{
                          fontSize: 12,
                          color: '#64748b',
                          fontFamily: 'monospace',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                          marginTop: 2,
                        }}
                      >
                        {ep.file}:{ep.line}
                      </div>
                    </div>
                  </div>

                  {/* Defect Status Badge */}
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexShrink: 0 }}>
                    {hasProven ? (
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 4,
                          padding: '3px 8px',
                          borderRadius: 4,
                          backgroundColor: 'rgba(244, 63, 94, 0.15)',
                          border: '1px solid rgba(244, 63, 94, 0.4)',
                          color: '#f43f5e',
                          fontSize: 11,
                          fontWeight: 700,
                        }}
                      >
                        <ShieldAlert size={12} />
                        <span>{ep.blindspots?.proven} Proven Defect</span>
                      </div>
                    ) : hasPotential ? (
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 4,
                          padding: '3px 8px',
                          borderRadius: 4,
                          backgroundColor: 'rgba(245, 158, 11, 0.15)',
                          border: '1px solid rgba(245, 158, 11, 0.4)',
                          color: '#f59e0b',
                          fontSize: 11,
                          fontWeight: 600,
                        }}
                      >
                        <span>{ep.blindspots?.potential} Potential</span>
                      </div>
                    ) : (
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 4,
                          padding: '3px 8px',
                          borderRadius: 4,
                          backgroundColor: 'rgba(16, 185, 129, 0.1)',
                          color: '#10b981',
                          fontSize: 11,
                          fontWeight: 600,
                        }}
                      >
                        <ShieldCheck size={12} />
                        <span>Safe</span>
                      </div>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>

        {/* Footer shortcuts */}
        <div
          style={{
            padding: '10px 18px',
            borderTop: '1px solid #1e293b',
            backgroundColor: '#0a0e17',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            fontSize: 12,
            color: '#64748b',
          }}
        >
          <div style={{ display: 'flex', gap: 14 }}>
            <span>
              <kbd style={{ backgroundColor: '#1e293b', padding: '1px 5px', borderRadius: 3 }}>↑</kbd>{' '}
              <kbd style={{ backgroundColor: '#1e293b', padding: '1px 5px', borderRadius: 3 }}>↓</kbd>{' '}
              Navigate
            </span>
            <span>
              <kbd style={{ backgroundColor: '#1e293b', padding: '1px 5px', borderRadius: 3 }}>↵</kbd>{' '}
              Select
            </span>
            <span>
              <kbd style={{ backgroundColor: '#1e293b', padding: '1px 5px', borderRadius: 3 }}>esc</kbd>{' '}
              Close
            </span>
          </div>
          <div>{filtered.length} entry points</div>
        </div>
      </div>
    </div>
  );
};
