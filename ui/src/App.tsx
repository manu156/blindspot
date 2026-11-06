import React, { useEffect, useState } from 'react';
import { PipelineResult, Milestone } from './types';
import { FlowCanvas } from './components/FlowCanvas';
import { InspectorDrawer } from './components/InspectorDrawer';
import { CheckCircle2, ShieldCheck, Sparkles, RefreshCw, FileCode } from 'lucide-react';

export const App: React.FC = () => {
  const [data, setData] = useState<PipelineResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedMilestone, setSelectedMilestone] = useState<Milestone | null>(null);

  const fetchData = async () => {
    try {
      setLoading(true);
      setError(null);
      const res = await fetch('/api/analysis');
      if (!res.ok) {
        throw new Error(`Failed to load analysis: ${res.statusText}`);
      }
      const json: PipelineResult = await res.json();
      setData(json);
      // Select first milestone by default
      if (json.milestones && json.milestones.milestones.length > 0) {
        setSelectedMilestone(json.milestones.milestones[0]);
      }
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchData();
  }, []);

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
          onClick={fetchData}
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

  return (
    <div style={{ display: 'flex', flexDirection: 'column', width: '100vw', height: '100vh' }}>
      {/* Top Bar */}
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
        }}
      >
        {/* Left: Branding & Target Info */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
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

          <div style={{ height: 20, width: 1, backgroundColor: '#334155' }} />

          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <FileCode size={16} color="#94a3b8" />
            <span style={{ fontSize: 13, color: '#94a3b8', fontFamily: 'JetBrains Mono, monospace' }}>
              {analysis.file}
            </span>
            <span style={{ fontSize: 13, color: '#64748b' }}>::</span>
            <span style={{ fontSize: 14, fontWeight: 700, color: '#38bdf8', fontFamily: 'JetBrains Mono, monospace' }}>
              {analysis.function}
            </span>
          </div>
        </div>

        {/* Right: Verification Badges & Stats */}
        <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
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
          {milestones && (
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
                {milestones.milestones.length} Milestones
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
            <span style={{ color: '#94a3b8' }}>Raw CFG Paths:</span>
            <span style={{ fontWeight: 600, color: '#f8fafc' }}>{analysis.total_paths}</span>
          </div>
        </div>
      </header>

      {/* Main Flow Workspace */}
      <main style={{ flex: 1, position: 'relative', overflow: 'hidden' }}>
        {milestones ? (
          <FlowCanvas
            milestoneGraph={milestones}
            onSelectMilestone={setSelectedMilestone}
            selectedMilestoneId={selectedMilestone?.id}
          />
        ) : (
          <div style={{ padding: 40, color: '#94a3b8' }}>
            No milestone clustering available. Raw execution paths: {analysis.paths.length}
          </div>
        )}

        <InspectorDrawer
          milestone={selectedMilestone}
          allPaths={analysis.paths}
          onClose={() => setSelectedMilestone(null)}
        />
      </main>
    </div>
  );
};
