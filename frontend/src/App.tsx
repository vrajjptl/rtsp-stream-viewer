import { useCallback, useEffect, useState } from 'react';
import {
  LayoutGrid,
  Square,
  Grid2x2,
  Grid3x3,
  Pause,
  Play,
  HelpCircle,
  Activity,
  Video,
  RotateCcw,
  Server,
} from 'lucide-react';
import { AddStreamBar } from './components/AddStreamBar';
import { StreamTile } from './components/StreamTile';
import { SetupGuideModal } from './components/SetupGuideModal';
import { BackendSettingsModal } from './components/BackendSettingsModal';
import {
  checkHealth,
  createStream,
  deleteStream,
  fetchStreams,
  pauseStream,
  resumeStream,
} from './lib/api';
import type { GridLayout, StreamInfo } from './types/stream';

const STORAGE_KEY = 'rtsp_viewer_saved_streams_v1';

interface SavedStreamRef {
  name: string;
  url: string;
}

function loadSavedStreams(): SavedStreamRef[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as SavedStreamRef[];
    return Array.isArray(parsed) ? parsed.filter((item) => typeof item?.url === 'string') : [];
  } catch {
    return [];
  }
}

function saveStreamsToStorage(streams: StreamInfo[]): void {
  try {
    const refs: SavedStreamRef[] = streams.map((s) => ({ name: s.name, url: s.url }));
    localStorage.setItem(STORAGE_KEY, JSON.stringify(refs));
  } catch {
    // Ignore storage quota errors
  }
}

export default function App() {
  const [streams, setStreams] = useState<StreamInfo[]>([]);
  const [layout, setLayout] = useState<GridLayout>('auto');
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [backendOnline, setBackendOnline] = useState<boolean>(true);
  const [loading, setLoading] = useState<boolean>(true);
  const [bannerError, setBannerError] = useState<string>('');
  const [guideOpen, setGuideOpen] = useState<boolean>(false);
  const [settingsOpen, setSettingsOpen] = useState<boolean>(false);
  const [restorableStreams, setRestorableStreams] = useState<SavedStreamRef[]>([]);

  const loadInitialStreams = useCallback(async () => {
    setLoading(true);
    setBannerError('');
    try {
      const [healthy, serverStreams] = await Promise.all([checkHealth(), fetchStreams()]);
      setBackendOnline(healthy);
      setStreams(serverStreams);
      if (serverStreams.length === 0) {
        const saved = loadSavedStreams().filter((s) => !s.url.includes('***'));
        setRestorableStreams(saved);
      } else {
        saveStreamsToStorage(serverStreams);
        setRestorableStreams([]);
      }
    } catch (err) {
      setBackendOnline(false);
      setBannerError(
        err instanceof Error
          ? `Cannot reach Go backend: ${err.message}`
          : 'Cannot reach Go backend server.'
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadInitialStreams();
    const timer = window.setInterval(async () => {
      const healthy = await checkHealth();
      setBackendOnline(healthy);
    }, 15000);
    return () => window.clearInterval(timer);
  }, [loadInitialStreams]);

  const handleAddStream = async (name: string, url: string) => {
    const { stream } = await createStream(name, url);
    setStreams((prev) => {
      const next = prev.some((s) => s.id === stream.id)
        ? prev.map((s) => (s.id === stream.id ? stream : s))
        : [...prev, stream];
      saveStreamsToStorage(next);
      return next;
    });
    setRestorableStreams([]);
    setBackendOnline(true);
  };

  const handleTogglePause = async (id: string, nextPaused: boolean) => {
    const updated = nextPaused ? await pauseStream(id) : await resumeStream(id);
    setStreams((prev) => prev.map((s) => (s.id === id ? updated : s)));
  };

  const handleRemoveStream = async (id: string) => {
    await deleteStream(id);
    setStreams((prev) => {
      const next = prev.filter((s) => s.id !== id);
      saveStreamsToStorage(next);
      return next;
    });
    if (expandedId === id) {
      setExpandedId(null);
    }
  };

  const handleBulkPause = async (pauseAll: boolean) => {
    const targets = streams.filter((s) => s.paused !== pauseAll);
    const updatedList = await Promise.all(
      targets.map((s) => (pauseAll ? pauseStream(s.id) : resumeStream(s.id)))
    );
    const updatedMap = new Map(updatedList.map((s) => [s.id, s]));
    setStreams((prev) => prev.map((s) => updatedMap.get(s.id) ?? s));
  };

  const handleRestoreSaved = async () => {
    for (const item of restorableStreams) {
      try {
        await handleAddStream(item.name, item.url);
      } catch {
        // Skip invalid/failed restore items
      }
    }
    setRestorableStreams([]);
  };

  const visibleStreams = expandedId ? streams.filter((s) => s.id === expandedId) : streams;
  const effectiveGridClass = (() => {
    if (expandedId) return 'grid-1x1';
    if (layout !== 'auto') return `grid-${layout}`;
    if (visibleStreams.length <= 1) return 'grid-1x1';
    if (visibleStreams.length <= 4) return 'grid-2x2';
    return 'grid-3x3';
  })();

  const allPaused = streams.length > 0 && streams.every((s) => s.paused);

  return (
    <div className="app-shell">
      <header className="top-bar">
        <div className="brand">
          <div className="brand-mark" aria-hidden="true">
            <Video size={18} />
          </div>
          <div>
            <h1 className="brand-title">RTSP Stream Viewer</h1>
            <p className="brand-subtitle">Go + FFmpeg WebSocket Multi-Stream Console</p>
          </div>
        </div>

        <div className="toolbar">
          <span className={`health-pill ${backendOnline ? 'health-online' : 'health-offline'}`}>
            <Activity size={13} aria-hidden="true" />
            {backendOnline ? 'Backend Online' : 'Backend Offline'}
          </span>

          <div className="layout-switcher" role="group" aria-label="Grid layout">
            {(
              [
                { id: 'auto', label: 'Auto', icon: LayoutGrid },
                { id: '1x1', label: '1×1', icon: Square },
                { id: '2x2', label: '2×2', icon: Grid2x2 },
                { id: '3x3', label: '3×3', icon: Grid3x3 },
              ] as const
            ).map(({ id, label, icon: Icon }) => (
              <button
                key={id}
                type="button"
                className={`layout-btn ${layout === id && !expandedId ? 'active' : ''}`}
                onClick={() => {
                  setExpandedId(null);
                  setLayout(id);
                }}
                aria-pressed={layout === id && !expandedId}
                title={`${label} layout`}
              >
                <Icon size={14} aria-hidden="true" />
                <span>{label}</span>
              </button>
            ))}
          </div>

          {streams.length > 1 && (
            <button
              type="button"
              className="btn btn-sm btn-secondary"
              onClick={() => void handleBulkPause(!allPaused)}
            >
              {allPaused ? <Play size={14} aria-hidden="true" /> : <Pause size={14} aria-hidden="true" />}
              <span>{allPaused ? 'Play All' : 'Pause All'}</span>
            </button>
          )}

          <button
            type="button"
            className="btn btn-sm btn-secondary"
            onClick={() => setSettingsOpen(true)}
          >
            <Server size={14} aria-hidden="true" />
            <span>Backend URL</span>
          </button>

          <button
            type="button"
            className="btn btn-sm btn-secondary"
            onClick={() => setGuideOpen(true)}
          >
            <HelpCircle size={14} aria-hidden="true" />
            <span>Test Streams</span>
          </button>
        </div>
      </header>

      <main className="main-content">
        <AddStreamBar onAdd={handleAddStream} />

        {bannerError && (
          <div className="banner banner-error" role="alert">
            <span>{bannerError}</span>
            <div className="banner-actions">
              <button type="button" className="btn btn-sm btn-secondary" onClick={() => setSettingsOpen(true)}>
                <Server size={14} aria-hidden="true" />
                Configure Backend
              </button>
              <button type="button" className="btn btn-sm btn-secondary" onClick={() => void loadInitialStreams()}>
                Retry Connection
              </button>
            </div>
          </div>
        )}

        {restorableStreams.length > 0 && streams.length === 0 && !loading && (
          <div className="banner banner-info">
            <span>
              Found {restorableStreams.length} previously viewed stream
              {restorableStreams.length > 1 ? 's' : ''} in this browser.
            </span>
            <div className="banner-actions">
              <button type="button" className="btn btn-sm btn-primary" onClick={() => void handleRestoreSaved()}>
                <RotateCcw size={14} aria-hidden="true" />
                Restore Streams
              </button>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => {
                  localStorage.removeItem(STORAGE_KEY);
                  setRestorableStreams([]);
                }}
              >
                Dismiss
              </button>
            </div>
          </div>
        )}

        {loading ? (
          <div className="empty-state">
            <p>Loading active streams...</p>
          </div>
        ) : visibleStreams.length === 0 ? (
          <div className="empty-state">
            <Video size={36} className="empty-icon" aria-hidden="true" />
            <h2>No live streams added yet</h2>
            <p>
              Paste an <code>rtsp://</code> URL above or select a MediaMTX preset to begin streaming video over
              WebSockets.
            </p>
          </div>
        ) : (
          <section className={`stream-grid ${effectiveGridClass}`} aria-label="Live RTSP Streams">
            {visibleStreams.map((stream) => (
              <StreamTile
                key={stream.id}
                stream={stream}
                isExpanded={expandedId === stream.id}
                onToggleExpand={(id) => setExpandedId((prev) => (prev === id ? null : id))}
                onTogglePause={handleTogglePause}
                onRemove={handleRemoveStream}
              />
            ))}
          </section>
        )}
      </main>

      <SetupGuideModal open={guideOpen} onClose={() => setGuideOpen(false)} />
      <BackendSettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onSaved={() => void loadInitialStreams()}
      />
    </div>
  );
}
