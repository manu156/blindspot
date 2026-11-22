import React, { useEffect, useState } from 'react';
import { PipelineResult, Milestone, ProjectManifest, EntryPoint } from './types';
import { FlowCanvas } from './components/FlowCanvas';
import { InspectorDrawer } from './components/InspectorDrawer';
import { ProjectHub } from './components/ProjectHub';
import { CommandPalette } from './components/CommandPalette';
import { CodeSidebar } from './components/CodeSidebar';
import {
  CheckCircle2,
  ShieldCheck,
  Sparkles,
  RefreshCw,
  FileCode,
  LayoutGrid,
  ChevronDown,
  Globe,
  Terminal,
  Package,
  Zap,
  Search,
  Code2,
} from 'lucide-react';

export const App: React.FC = () => {
  const [data, setData] = useState<PipelineResult | null>(null);
  const [manifest, setManifest] = useState<ProjectManifest | null>(null);
  const [currentEntryPoint, setCurrentEntryPoint] = useState<EntryPoint | null>(null);
  const [viewMode, setViewMode] = useState<'hub' | 'canvas'>('hub');
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [codeSidebarOpen, setCodeSidebarOpen] = useState(true);
  const [loading, setLoading] = useState(true);
  const [functionLoading, setFunctionLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedMilestone, setSelectedMilestone] = useState<Milestone | null>(null);

  // Initial load: project manifest + default analysis
  const initApp = async () => {
    try {
      setLoading(true);
      setError(null);

      // Check project manifest
      let projectData: ProjectManifest | null = null;
      try {
        const projRes = await fetch('/api/project');
        if (projRes.ok) {
          projectData = await projRes.json();
          if (projectData && projectData.entry_points && projectData.entry_points.length > 0) {
            setManifest(projectData);
            // Default view mode: hub if multiple entry points exist
            setViewMode('hub');
          }
        }
      } catch (e) {
        // Ignore and fallback to single function
      }

      // Fetch default analysis
      const res = await fetch('/api/analysis');
      if (!res.ok) {
        throw new Error(`Failed to load analysis: ${res.statusText}`);
      }
      const json: PipelineResult = await res.json();
      setData(json);

      if (json.milestones && json.milestones.milestones && json.milestones.milestones.length > 0) {
        setSelectedMilestone(json.milestones.milestones[0]);
      }

      // If no project entry points or only 1, default directly to canvas
      if (!projectData || !projectData.entry_points || projectData.entry_points.length <= 1) {
        setViewMode('canvas');
      }

      // Match current entry point if available
      if (projectData && projectData.entry_points) {
        const matched = projectData.entry_points.find(
          (ep) => ep.name === json.analysis?.function || ep.file === json.analysis?.file
        );
        if (matched) {
          setCurrentEntryPoint(matched);
        } else if (projectData.entry_points.length > 0) {
          setCurrentEntryPoint(projectData.entry_points[0]);
        }
      }
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    initApp();
  }, []);

  // Global keyboard shortcut for Command Palette (Cmd+K / Ctrl+K) and Code Sidebar (Cmd+B / Ctrl+B)
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((prev) => !prev);
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'b') {
        e.preventDefault();
        setCodeSidebarOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, []);

  // Switch active entry point
  const handleSelectEntryPoint = async (ep: EntryPoint) => {
    setCurrentEntryPoint(ep);
    try {
      setFunctionLoading(true);
      const res = await fetch(`/api/analysis?id=${encodeURIComponent(ep.id)}`);
      if (!res.ok) {
        throw new Error(`Failed to load analysis for ${ep.name}`);
      }
      const json: PipelineResult = await res.json();
      setData(json);
      if (json.milestones && json.milestones.milestones && json.milestones.milestones.length > 0) {
        setSelectedMilestone(json.milestones.milestones[0]);
      } else {
        setSelectedMilestone(null);
      }
      setViewMode('canvas');
    } catch (err: any) {
      console.error(err);
    } finally {
      setFunctionLoading(false);
    }
  };

  if (loading) {
    return (
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          justifyContent: 'center',
          height: '100vh',
          backgroundColor: '#0a0e17',
          color: '#f8fafc',
          gap: 16,
        }}
      >
        <RefreshCw size={32} color="#38bdf8" style={{ animation: 'spin 1s linear infinite' }} />
        <div style={{ fontSize: 16, fontWeight: 600 }}>Loading Formally Verified Execution Map...</div>
      </div>
    );
  }

  if (error || !data) {
    return (
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          justifyContent: 'center',
          height: '100vh',
          backgroundColor: '#0a0e17',
          color: '#f87171',
          gap: 12,
        }}
      >
        <div style={{ fontSize: 18, fontWeight: 700 }}>Analysis Data Unavailable</div>
        <div style={{ fontSize: 14, color: '#94a3b8' }}>{error}</div>
        <button
          onClick={initApp}
          style={{
            marginTop: 12,
            padding: '8px 16px',
            backgroundColor: '#1e293b',
            color: '#f8fafc',
            border: 'none',
            borderRadius: 6,
            cursor: 'pointer',
          }}
        >
          Retry Connection
        </button>
      </div>
    );
  }

  const milestones = data.milestones;
  const analysis = data.analysis;
  const pruneStats = data.prune_stats;

  const getCategoryIcon = (category?: string) => {
    switch (category) {
      case 'route':
        return <Globe size={14} color="#38bdf8" />;
      case 'cli':
        return <Terminal size={14} color="#c084fc" />;
      case 'worker':
        return <Zap size={14} color="#fbbf24" />;
      default:
        return <Package size={14} color="#34d399" />;
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', width: '100vw', height: '100vh', backgroundColor: '#0a0e17' }}>
      {/* Top Navigation Bar */}
      <header
        style={{
          height: 60,
          backgroundColor: '#0f172a',
          borderBottom: '1px solid #1e293b',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '0 24px',
          zIndex: 20,
          flexShrink: 0,
        }}
      >
        {/* Left: Branding & Navigation Controls */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
          {/* Logo */}
          <div
            onClick={() => manifest && setViewMode('hub')}
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              cursor: manifest ? 'pointer' : 'default',
            }}
          >
            <div
              style={{
                width: 28,
                height: 28,
                borderRadius: 6,
                backgroundColor: '#38bdf8',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontWeight: 900,
                fontSize: 16,
                color: '#0a0e17',
              }}
            >
              B
            </div>
            <span style={{ fontSize: 16, fontWeight: 800, letterSpacing: '-0.02em', color: '#f8fafc' }}>
              Blindspot
            </span>
          </div>

          {/* Project Hub Link Button if Project Mode */}
          {manifest && manifest.entry_points.length > 0 && (
            <>
              <div style={{ height: 20, width: 1, backgroundColor: '#334155' }} />

              <button
                onClick={() => setViewMode(viewMode === 'hub' ? 'canvas' : 'hub')}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '6px 12px',
                  borderRadius: 6,
                  backgroundColor: viewMode === 'hub' ? '#1e293b' : 'transparent',
                  border: viewMode === 'hub' ? '1px solid #38bdf8' : '1px solid #334155',
                  color: viewMode === 'hub' ? '#38bdf8' : '#94a3b8',
                  fontSize: 13,
                  fontWeight: 600,
                  cursor: 'pointer',
                  transition: 'all 0.15s ease',
                }}
              >
                <LayoutGrid size={14} />
                <span>Project Hub</span>
                <span
                  style={{
                    fontSize: 11,
                    padding: '1px 6px',
                    borderRadius: 10,
                    backgroundColor: '#0f172a',
                    color: '#f8fafc',
                  }}
                >
                  {manifest.entry_points.length}
                </span>
              </button>
            </>
          )}

          {/* Canvas Mode: Active Entry Point Switcher */}
          {viewMode === 'canvas' && (
            <>
              <div style={{ height: 20, width: 1, backgroundColor: '#334155' }} />

              <button
                onClick={() => setPaletteOpen(true)}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  backgroundColor: '#141e33',
                  border: '1px solid #1e293b',
                  borderRadius: 6,
                  padding: '5px 12px',
                  cursor: 'pointer',
                  transition: 'border-color 0.15s ease',
                }}
                onMouseEnter={(e) => (e.currentTarget.style.borderColor = '#38bdf8')}
                onMouseLeave={(e) => (e.currentTarget.style.borderColor = '#1e293b')}
              >
                {getCategoryIcon(currentEntryPoint?.category)}

                {currentEntryPoint?.route_info && (
                  <span
                    style={{
                      fontSize: 11,
                      fontWeight: 700,
                      color: '#38bdf8',
                      backgroundColor: 'rgba(56, 189, 248, 0.1)',
                      padding: '1px 5px',
                      borderRadius: 3,
                      fontFamily: 'monospace',
                    }}
                  >
                    {currentEntryPoint.route_info.method} {currentEntryPoint.route_info.path}
                  </span>
                )}

                <span
                  style={{
                    fontSize: 13,
                    fontWeight: 700,
                    color: '#f8fafc',
                    fontFamily: 'JetBrains Mono, monospace',
                  }}
                >
                  {analysis?.function || 'Function'}
                </span>

                <ChevronDown size={14} color="#64748b" />
              </button>

              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                <FileCode size={14} color="#64748b" />
                <span style={{ fontSize: 12, color: '#64748b', fontFamily: 'JetBrains Mono, monospace' }}>
                  {analysis?.file || ''}
                </span>
              </div>

              <div style={{ height: 20, width: 1, backgroundColor: '#334155' }} />

              <button
                onClick={() => setCodeSidebarOpen((prev) => !prev)}
                title="Toggle Source Code Sidebar (Cmd+B)"
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 6,
                  padding: '5px 10px',
                  borderRadius: 6,
                  backgroundColor: codeSidebarOpen ? '#141e33' : 'transparent',
                  border: codeSidebarOpen ? '1px solid #38bdf8' : '1px solid #334155',
                  color: codeSidebarOpen ? '#38bdf8' : '#94a3b8',
                  fontSize: 12,
                  fontWeight: 600,
                  cursor: 'pointer',
                  transition: 'all 0.15s ease',
                }}
              >
                <Code2 size={13} color={codeSidebarOpen ? '#38bdf8' : '#94a3b8'} />
                <span>Code</span>
                <kbd
                  style={{
                    fontSize: 10,
                    backgroundColor: '#1e293b',
                    padding: '1px 4px',
                    borderRadius: 3,
                    color: '#f8fafc',
                  }}
                >
                  ⌘B
                </kbd>
              </button>
            </>
          )}
        </div>

        {/* Right: Quick Search Button & Verification Badges */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
          {/* Quick-Jump Trigger */}
          {manifest && (
            <button
              onClick={() => setPaletteOpen(true)}
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 8,
                backgroundColor: '#141e33',
                border: '1px solid #1e293b',
                color: '#94a3b8',
                padding: '5px 10px',
                borderRadius: 6,
                fontSize: 12,
                cursor: 'pointer',
              }}
            >
              <Search size={13} color="#38bdf8" />
              <span>Quick Jump</span>
              <kbd style={{ backgroundColor: '#1e293b', padding: '1px 4px', borderRadius: 3, color: '#f8fafc' }}>
                ⌘K
              </kbd>
            </button>
          )}

          {/* Z3 Status */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 6,
              backgroundColor: '#141e33',
              border: '1px solid #1e293b',
              padding: '6px 12px',
              borderRadius: 6,
              fontSize: 12,
            }}
          >
            <ShieldCheck size={14} color="#10b981" />
            <span style={{ color: '#94a3b8' }}>SMT (Z3):</span>
            <span style={{ fontWeight: 600, color: '#10b981' }}>
              {pruneStats?.feasible ?? analysis.total_paths}/{pruneStats?.total ?? analysis.total_paths} Feasible
            </span>
            {pruneStats && pruneStats.pruned > 0 && (
              <span style={{ color: '#f43f5e', fontSize: 11 }}>({pruneStats.pruned} unsat pruned)</span>
            )}
          </div>

          {/* Milestone clustering badge */}
          {milestones && (milestones.milestones || []).length > 0 && (
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 6,
                backgroundColor: '#141e33',
                border: '1px solid #1e293b',
                padding: '6px 12px',
                borderRadius: 6,
                fontSize: 12,
              }}
            >
              <Sparkles size={14} color="#a855f7" />
              <span style={{ color: '#94a3b8' }}>Intent Clusters:</span>
              <span style={{ fontWeight: 600, color: '#c084fc' }}>
                {(milestones.milestones || []).length} Milestones
              </span>
            </div>
          )}

          {/* Success paths badge */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 6,
              backgroundColor: '#141e33',
              border: '1px solid #1e293b',
              padding: '6px 12px',
              borderRadius: 6,
              fontSize: 12,
            }}
          >
            <CheckCircle2 size={14} color="#38bdf8" />
            <span style={{ color: '#94a3b8' }}>Raw Paths:</span>
            <span style={{ fontWeight: 600, color: '#f8fafc' }}>{analysis?.total_paths || 0}</span>
          </div>
        </div>
      </header>

      {/* Main Workspace: Hub View vs Flow Canvas View */}
      <main style={{ flex: 1, position: 'relative', overflow: 'hidden', display: 'flex' }}>
        {viewMode === 'hub' && manifest ? (
          <ProjectHub
            manifest={manifest}
            onSelectEntryPoint={handleSelectEntryPoint}
            onOpenCommandPalette={() => setPaletteOpen(true)}
          />
        ) : (
          <div style={{ display: 'flex', width: '100%', height: '100%', position: 'relative', overflow: 'hidden' }}>
            <CodeSidebar
              isOpen={codeSidebarOpen}
              onToggle={() => setCodeSidebarOpen((prev) => !prev)}
              filePath={analysis?.file || ''}
              functionName={analysis?.function || ''}
              functionRange={analysis?.function_range}
              selectedMilestone={selectedMilestone}
              allMilestones={milestones?.milestones || []}
              blindspots={data.blindspots || milestones?.blindspots || []}
              onSelectMilestone={setSelectedMilestone}
            />

            <div style={{ flex: 1, height: '100%', position: 'relative', overflow: 'hidden' }}>
              {functionLoading ? (
                <div
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    alignItems: 'center',
                    justifyContent: 'center',
                    width: '100%',
                    height: '100%',
                    backgroundColor: '#0a0e17',
                    color: '#f8fafc',
                    gap: 16,
                  }}
                >
                  <RefreshCw size={28} color="#38bdf8" style={{ animation: 'spin 1s linear infinite' }} />
                  <div style={{ fontSize: 14, color: '#94a3b8' }}>Loading verified execution map...</div>
                </div>
              ) : milestones ? (
                <FlowCanvas
                  milestoneGraph={milestones}
                  onSelectMilestone={setSelectedMilestone}
                  selectedMilestoneId={selectedMilestone?.id}
                />
              ) : (
                <div style={{ padding: 40, color: '#94a3b8' }}>
                  No milestone clustering available. Raw execution paths: {(analysis?.paths || []).length}
                </div>
              )}

              <InspectorDrawer
                milestone={selectedMilestone}
                allPaths={analysis?.paths || []}
                onClose={() => setSelectedMilestone(null)}
              />
            </div>
          </div>
        )}
      </main>

      {/* Global Command Palette Modal */}
      {manifest && (
        <CommandPalette
          isOpen={paletteOpen}
          onClose={() => setPaletteOpen(false)}
          entryPoints={manifest.entry_points}
          onSelect={handleSelectEntryPoint}
        />
      )}
    </div>
  );
};
