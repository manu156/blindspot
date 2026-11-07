import React, { useState, useMemo } from 'react';
import { ProjectManifest, EntryPoint, EntryPointCategory } from '../types';
import {
  Globe,
  Terminal,
  Package,
  Zap,
  ShieldAlert,
  ShieldCheck,
  Search,
  ArrowRight,
  Filter,
  CheckCircle2,
  AlertTriangle,
  FolderTree,
} from 'lucide-react';

interface ProjectHubProps {
  manifest: ProjectManifest;
  onSelectEntryPoint: (ep: EntryPoint) => void;
  onOpenCommandPalette: () => void;
}

export const ProjectHub: React.FC<ProjectHubProps> = ({
  manifest,
  onSelectEntryPoint,
  onOpenCommandPalette,
}) => {
  const [selectedCategory, setSelectedCategory] = useState<string>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [onlyDefects, setOnlyDefects] = useState(false);

  const stats = manifest.stats;

  // Filter entry points
  const filteredEntryPoints = useMemo(() => {
    return (manifest.entry_points || []).filter((ep) => {
      // Category filter
      if (selectedCategory !== 'all' && ep.category !== selectedCategory) {
        return false;
      }

      // Defect filter
      const hasDefects =
        ep.blindspots && (ep.blindspots.proven > 0 || ep.blindspots.potential > 0);
      if (onlyDefects && !hasDefects) {
        return false;
      }

      // Search query
      if (searchQuery.trim() !== '') {
        const q = searchQuery.toLowerCase();
        const matchesName = ep.name.toLowerCase().includes(q);
        const matchesFile = ep.file.toLowerCase().includes(q);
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

        if (!matchesName && !matchesFile && !matchesRoute && !matchesDefect) {
          return false;
        }
      }

      return true;
    });
  }, [manifest.entry_points, selectedCategory, onlyDefects, searchQuery]);

  const getCategoryBadge = (ep: EntryPoint) => {
    switch (ep.category) {
      case 'route':
        return (
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
              padding: '2px 8px',
              borderRadius: 6,
              backgroundColor: 'rgba(56, 189, 248, 0.15)',
              border: '1px solid rgba(56, 189, 248, 0.3)',
              color: '#38bdf8',
              fontSize: 11,
              fontWeight: 700,
              fontFamily: 'monospace',
            }}
          >
            <Globe size={12} />
            <span>{ep.route_info?.method || 'HTTP'}</span>
            <span style={{ color: '#94a3b8', fontWeight: 500 }}>
              {ep.route_info?.path || ''}
            </span>
          </div>
        );
      case 'cli':
        return (
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
              padding: '2px 8px',
              borderRadius: 6,
              backgroundColor: 'rgba(168, 85, 247, 0.15)',
              border: '1px solid rgba(168, 85, 247, 0.3)',
              color: '#c084fc',
              fontSize: 11,
              fontWeight: 700,
            }}
          >
            <Terminal size={12} />
            <span>CLI Command</span>
          </div>
        );
      case 'worker':
        return (
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
              padding: '2px 8px',
              borderRadius: 6,
              backgroundColor: 'rgba(245, 158, 11, 0.15)',
              border: '1px solid rgba(245, 158, 11, 0.3)',
              color: '#fbbf24',
              fontSize: 11,
              fontWeight: 700,
            }}
          >
            <Zap size={12} />
            <span>Worker / Consumer</span>
          </div>
        );
      default:
        return (
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 5,
              padding: '2px 8px',
              borderRadius: 6,
              backgroundColor: 'rgba(16, 185, 129, 0.15)',
              border: '1px solid rgba(16, 185, 129, 0.3)',
              color: '#34d399',
              fontSize: 11,
              fontWeight: 700,
            }}
          >
            <Package size={12} />
            <span>Public API</span>
          </div>
        );
    }
  };

  return (
    <div
      style={{
        flex: 1,
        overflowY: 'auto',
        backgroundColor: '#0a0e17',
        color: '#f8fafc',
        padding: '32px 48px',
      }}
    >
      {/* Project Overview Banner */}
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'flex-start',
          marginBottom: 32,
          flexWrap: 'wrap',
          gap: 20,
        }}
      >
        <div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 6 }}>
            <FolderTree size={20} color="#38bdf8" />
            <span style={{ fontSize: 13, color: '#94a3b8', fontFamily: 'monospace' }}>
              {manifest.root_path}
            </span>
          </div>
          <h1 style={{ fontSize: 28, fontWeight: 800, letterSpacing: '-0.03em', color: '#f8fafc' }}>
            {manifest.name} <span style={{ color: '#38bdf8' }}>Project Hub</span>
          </h1>
          <p style={{ fontSize: 14, color: '#64748b', marginTop: 4 }}>
            Classified entry points verified with Z3 SMT solver and SSA symbolic path enumeration.
          </p>
        </div>

        {/* Global Quick-Jump Button */}
        <button
          onClick={onOpenCommandPalette}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 12,
            backgroundColor: '#141e33',
            border: '1px solid #1e293b',
            color: '#f8fafc',
            padding: '10px 18px',
            borderRadius: 8,
            cursor: 'pointer',
            boxShadow: '0 4px 12px rgba(0, 0, 0, 0.2)',
            transition: 'all 0.15s ease',
          }}
          onMouseEnter={(e) => (e.currentTarget.style.borderColor = '#38bdf8')}
          onMouseLeave={(e) => (e.currentTarget.style.borderColor = '#1e293b')}
        >
          <Search size={16} color="#38bdf8" />
          <span style={{ fontSize: 13, color: '#94a3b8' }}>Search any route or function...</span>
          <span
            style={{
              fontSize: 11,
              padding: '2px 8px',
              borderRadius: 4,
              backgroundColor: '#1e293b',
              color: '#38bdf8',
              fontFamily: 'monospace',
              fontWeight: 700,
            }}
          >
            ⌘K
          </span>
        </button>
      </div>

      {/* Metric Cards Row */}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
          gap: 16,
          marginBottom: 32,
        }}
      >
        {/* Total Entry Points */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
          }}
        >
          <div style={{ fontSize: 12, color: '#94a3b8', fontWeight: 600 }}>Total Entry Points</div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#f8fafc' }}>
            {stats.total_entry_points}
          </div>
          <div style={{ fontSize: 11, color: '#64748b', marginTop: 4 }}>
            Discovered from AST & SSA
          </div>
        </div>

        {/* Proven Defects */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: stats.vulnerable_count > 0 ? '1px solid rgba(244, 63, 94, 0.4)' : '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
            boxShadow:
              stats.vulnerable_count > 0 ? '0 0 16px rgba(244, 63, 94, 0.08)' : 'none',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <ShieldAlert size={14} color="#f43f5e" />
            <span style={{ fontSize: 12, color: '#f43f5e', fontWeight: 700 }}>
              Proven Vulnerable
            </span>
          </div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#f43f5e' }}>
            {stats.vulnerable_count}
          </div>
          <div style={{ fontSize: 11, color: '#94a3b8', marginTop: 4 }}>
            With Z3 SAT counterexamples
          </div>
        </div>

        {/* HTTP & RPC Routes */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <Globe size={14} color="#38bdf8" />
            <span style={{ fontSize: 12, color: '#94a3b8', fontWeight: 600 }}>HTTP / RPC Routes</span>
          </div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#38bdf8' }}>
            {stats.routes_count}
          </div>
          <div style={{ fontSize: 11, color: '#64748b', marginTop: 4 }}>
            net/http, Gin, Echo, gRPC
          </div>
        </div>

        {/* CLI Commands */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <Terminal size={14} color="#c084fc" />
            <span style={{ fontSize: 12, color: '#94a3b8', fontWeight: 600 }}>CLI Commands</span>
          </div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#c084fc' }}>
            {stats.cli_count}
          </div>
          <div style={{ fontSize: 11, color: '#64748b', marginTop: 4 }}>
            main() & Cobra commands
          </div>
        </div>

        {/* Public APIs */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <Package size={14} color="#34d399" />
            <span style={{ fontSize: 12, color: '#94a3b8', fontWeight: 600 }}>Public APIs</span>
          </div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#34d399' }}>
            {stats.public_api_count}
          </div>
          <div style={{ fontSize: 11, color: '#64748b', marginTop: 4 }}>
            Exported functions
          </div>
        </div>

        {/* Workers */}
        <div
          style={{
            backgroundColor: '#0f172a',
            border: '1px solid #1e293b',
            borderRadius: 10,
            padding: '16px 20px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <Zap size={14} color="#fbbf24" />
            <span style={{ fontSize: 12, color: '#94a3b8', fontWeight: 600 }}>Workers</span>
          </div>
          <div style={{ fontSize: 24, fontWeight: 800, marginTop: 4, color: '#fbbf24' }}>
            {stats.worker_count}
          </div>
          <div style={{ fontSize: 11, color: '#64748b', marginTop: 4 }}>
            Consumers & Reconcilers
          </div>
        </div>
      </div>

      {/* Filter and Category Navigation */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          marginBottom: 24,
          paddingBottom: 16,
          borderBottom: '1px solid #1e293b',
          flexWrap: 'wrap',
          gap: 16,
        }}
      >
        {/* Category Pills */}
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          {[
            { id: 'all', label: 'All Entry Points', count: (manifest.entry_points || []).length },
            { id: 'route', label: '🌐 Routes', count: stats.routes_count },
            { id: 'cli', label: '🚀 CLI', count: stats.cli_count },
            { id: 'public_api', label: '📦 Public APIs', count: stats.public_api_count },
            { id: 'worker', label: '⚡ Workers', count: stats.worker_count },
          ].map((cat) => {
            const isActive = selectedCategory === cat.id;
            return (
              <button
                key={cat.id}
                onClick={() => setSelectedCategory(cat.id)}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '7px 14px',
                  borderRadius: 20,
                  fontSize: 13,
                  fontWeight: 600,
                  border: isActive ? '1px solid #38bdf8' : '1px solid #1e293b',
                  backgroundColor: isActive ? 'rgba(56, 189, 248, 0.15)' : '#0f172a',
                  color: isActive ? '#38bdf8' : '#94a3b8',
                  cursor: 'pointer',
                  transition: 'all 0.15s ease',
                }}
              >
                <span>{cat.label}</span>
                <span
                  style={{
                    fontSize: 11,
                    padding: '1px 6px',
                    borderRadius: 10,
                    backgroundColor: isActive ? '#38bdf8' : '#1e293b',
                    color: isActive ? '#0a0e17' : '#94a3b8',
                    fontWeight: 700,
                  }}
                >
                  {cat.count}
                </span>
              </button>
            );
          })}
        </div>

        {/* Defect toggle and search box */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 14 }}>
          {/* Only Defects Toggle */}
          <label
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              fontSize: 13,
              fontWeight: 600,
              color: onlyDefects ? '#f43f5e' : '#94a3b8',
              cursor: 'pointer',
              userSelect: 'none',
              padding: '6px 12px',
              borderRadius: 6,
              backgroundColor: onlyDefects ? 'rgba(244, 63, 94, 0.1)' : 'transparent',
              border: onlyDefects ? '1px solid rgba(244, 63, 94, 0.3)' : '1px solid transparent',
            }}
          >
            <input
              type="checkbox"
              checked={onlyDefects}
              onChange={(e) => setOnlyDefects(e.target.checked)}
              style={{ cursor: 'pointer', accentColor: '#f43f5e' }}
            />
            <AlertTriangle size={14} color={onlyDefects ? '#f43f5e' : '#64748b'} />
            <span>Only Show Defects</span>
          </label>

          {/* Inline Filter Input */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              backgroundColor: '#0f172a',
              border: '1px solid #1e293b',
              borderRadius: 6,
              padding: '6px 12px',
            }}
          >
            <Filter size={14} color="#64748b" />
            <input
              type="text"
              placeholder="Filter list..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              style={{
                backgroundColor: 'transparent',
                border: 'none',
                outline: 'none',
                color: '#f8fafc',
                fontSize: 13,
                width: 140,
              }}
            />
          </div>
        </div>
      </div>

      {/* Entry Points Grid */}
      {filteredEntryPoints.length === 0 ? (
        <div
          style={{
            padding: '60px 20px',
            textAlign: 'center',
            backgroundColor: '#0f172a',
            borderRadius: 12,
            border: '1px dashed #1e293b',
          }}
        >
          <div style={{ fontSize: 16, fontWeight: 600, color: '#94a3b8' }}>
            No entry points matched your filters
          </div>
          <div style={{ fontSize: 13, color: '#64748b', marginTop: 6 }}>
            Try clearing the search query or disabling the "Only Show Defects" filter.
          </div>
        </div>
      ) : (
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fill, minmax(360px, 1fr))',
            gap: 18,
          }}
        >
          {filteredEntryPoints.map((ep) => {
            const hasProven = ep.blindspots && ep.blindspots.proven > 0;
            const hasPotential = ep.blindspots && ep.blindspots.potential > 0;

            return (
              <div
                key={ep.id}
                onClick={() => onSelectEntryPoint(ep)}
                style={{
                  backgroundColor: '#0f172a',
                  border: hasProven ? '1px solid rgba(244, 63, 94, 0.4)' : '1px solid #1e293b',
                  borderRadius: 10,
                  padding: 20,
                  cursor: 'pointer',
                  display: 'flex',
                  flexDirection: 'column',
                  justifyContent: 'space-between',
                  gap: 16,
                  transition: 'all 0.2s ease',
                  boxShadow: hasProven
                    ? '0 4px 20px rgba(244, 63, 94, 0.06)'
                    : '0 4px 12px rgba(0, 0, 0, 0.1)',
                }}
                onMouseEnter={(e) => {
                  e.currentTarget.style.transform = 'translateY(-2px)';
                  e.currentTarget.style.borderColor = hasProven ? '#f43f5e' : '#38bdf8';
                  e.currentTarget.style.boxShadow = hasProven
                    ? '0 8px 24px rgba(244, 63, 94, 0.2)'
                    : '0 8px 24px rgba(56, 189, 248, 0.15)';
                }}
                onMouseLeave={(e) => {
                  e.currentTarget.style.transform = 'none';
                  e.currentTarget.style.borderColor = hasProven
                    ? 'rgba(244, 63, 94, 0.4)'
                    : '#1e293b';
                  e.currentTarget.style.boxShadow = hasProven
                    ? '0 4px 20px rgba(244, 63, 94, 0.06)'
                    : '0 4px 12px rgba(0, 0, 0, 0.1)';
                }}
              >
                {/* Card Top: Category and Status Badge */}
                <div>
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      marginBottom: 12,
                    }}
                  >
                    {getCategoryBadge(ep)}

                    {hasProven ? (
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 4,
                          padding: '2px 8px',
                          borderRadius: 4,
                          backgroundColor: 'rgba(244, 63, 94, 0.15)',
                          border: '1px solid rgba(244, 63, 94, 0.4)',
                          color: '#f43f5e',
                          fontSize: 11,
                          fontWeight: 700,
                        }}
                      >
                        <ShieldAlert size={12} />
                        <span>{ep.blindspots?.proven} Proven</span>
                      </div>
                    ) : hasPotential ? (
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 4,
                          padding: '2px 8px',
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
                          padding: '2px 8px',
                          borderRadius: 4,
                          backgroundColor: 'rgba(16, 185, 129, 0.1)',
                          color: '#10b981',
                          fontSize: 11,
                          fontWeight: 600,
                        }}
                      >
                        <ShieldCheck size={12} />
                        <span>Verified Safe</span>
                      </div>
                    )}
                  </div>

                  {/* Function Name */}
                  <div
                    style={{
                      fontSize: 16,
                      fontWeight: 700,
                      color: '#f8fafc',
                      fontFamily: 'JetBrains Mono, monospace',
                      letterSpacing: '-0.01em',
                    }}
                  >
                    {ep.name}
                  </div>

                  {/* File Path */}
                  <div
                    style={{
                      fontSize: 12,
                      color: '#64748b',
                      fontFamily: 'JetBrains Mono, monospace',
                      marginTop: 4,
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {ep.file}:{ep.line}
                  </div>
                </div>

                {/* Middle: Defect Pills if present */}
                {ep.blindspots && ep.blindspots.top_issues && ep.blindspots.top_issues.length > 0 && (
                  <div
                    style={{
                      backgroundColor: '#141e33',
                      borderRadius: 6,
                      padding: '8px 12px',
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 4,
                    }}
                  >
                    <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                      {ep.blindspots.top_issues.map((issue) => (
                        <span
                          key={issue.id}
                          style={{
                            fontSize: 10,
                            padding: '1px 6px',
                            borderRadius: 3,
                            backgroundColor:
                              issue.confidence === 'proven'
                                ? 'rgba(244, 63, 94, 0.2)'
                                : 'rgba(245, 158, 11, 0.2)',
                            color: issue.confidence === 'proven' ? '#f43f5e' : '#f59e0b',
                            fontWeight: 700,
                            fontFamily: 'monospace',
                          }}
                        >
                          {issue.type.toUpperCase()}
                        </span>
                      ))}
                    </div>
                    <div
                      style={{
                        fontSize: 11,
                        color: '#94a3b8',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      {ep.blindspots.top_issues[0].title}
                    </div>
                  </div>
                )}

                {/* Footer Action */}
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    paddingTop: 12,
                    borderTop: '1px solid #1e293b',
                    fontSize: 12,
                    fontWeight: 600,
                    color: '#38bdf8',
                  }}
                >
                  <span>Inspect Business Flow</span>
                  <ArrowRight size={14} />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
