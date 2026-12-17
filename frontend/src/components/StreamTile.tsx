import { useRef } from 'react';
import {
  Play,
  Pause,
  Trash2,
  RefreshCw,
  Maximize2,
  Minimize2,
  Camera,
  AlertTriangle,
  Loader2,
  Users,
} from 'lucide-react';
import { useStreamSocket } from '../hooks/useStreamSocket';
import { formatUptime } from '../lib/validation';
import type { StreamInfo, StreamState } from '../types/stream';

interface StreamTileProps {
  stream: StreamInfo;
  isExpanded: boolean;
  onToggleExpand: (id: string) => void;
  onTogglePause: (id: string, nextPaused: boolean) => Promise<void>;
  onRemove: (id: string) => Promise<void>;
}

const STATE_LABEL: Record<StreamState, string> = {
  live: 'LIVE',
  connecting: 'CONNECTING',
  reconnecting: 'RECONNECTING',
  paused: 'PAUSED',
  idle: 'IDLE',
  error: 'ERROR',
};

export function StreamTile({
  stream,
  isExpanded,
  onToggleExpand,
  onTogglePause,
  onRemove,
}: StreamTileProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const { state, stats, errorMessage, hasFrame, resolution, reconnect } = useStreamSocket({
    streamId: stream.id,
    initialState: stream.state,
    initialStats: stream.stats,
    paused: stream.paused,
    canvasRef,
  });

  const isPaused = stream.paused || state === 'paused';
  const showSpinner = state === 'connecting' || state === 'reconnecting';
  const showError = !isPaused && (state === 'error' || (state === 'reconnecting' && !!errorMessage));

  const handleSnapshot = () => {
    const canvas = canvasRef.current;
    if (!canvas || !hasFrame) return;
    const link = document.createElement('a');
    link.download = `${stream.name.replace(/[^a-z0-9_-]/gi, '_')}-${Date.now()}.png`;
    link.href = canvas.toDataURL('image/png');
    link.click();
  };

  return (
    <article className={`stream-tile ${isExpanded ? 'stream-tile-expanded' : ''}`}>
      <header className="tile-header">
        <div className="tile-identity">
          <span className={`status-pill status-${state}`}>
            <span className="status-dot" aria-hidden="true" />
            {STATE_LABEL[state]}
          </span>
          <div className="tile-titles">
            <h2 className="tile-name" title={stream.name}>
              {stream.name}
            </h2>
            <p className="tile-url" title={stream.url}>
              {stream.url}
            </p>
          </div>
        </div>

        <div className="tile-meta">
          {resolution && (
            <span className="meta-badge">
              {resolution.width}×{resolution.height}
            </span>
          )}
          <span className="meta-badge" title="Active viewers">
            <Users size={12} aria-hidden="true" />
            {stats.viewerCount}
          </span>
        </div>
      </header>

      <div className="tile-viewport">
        <canvas ref={canvasRef} className="stream-canvas" />

        {!hasFrame && !showError && !isPaused && (
          <div className="viewport-overlay">
            <Loader2 className="spin" size={28} aria-hidden="true" />
            <span className="overlay-title">
              {state === 'reconnecting' ? 'Reconnecting to RTSP source...' : 'Connecting to RTSP source...'}
            </span>
          </div>
        )}

        {isPaused && (
          <div className="viewport-overlay viewport-overlay-dim">
            <Pause size={28} aria-hidden="true" />
            <span className="overlay-title">Stream Paused</span>
            <button
              type="button"
              className="btn btn-sm btn-primary"
              onClick={() => void onTogglePause(stream.id, false)}
            >
              <Play size={14} aria-hidden="true" />
              Resume
            </button>
          </div>
        )}

        {showError && (
          <div className="viewport-overlay viewport-overlay-error">
            <AlertTriangle size={26} aria-hidden="true" />
            <span className="overlay-title">
              {showSpinner ? 'Reconnecting after stream interruption' : 'Stream connection error'}
            </span>
            <p className="overlay-detail">{errorMessage || stream.error || 'Unable to read RTSP stream'}</p>
            <button type="button" className="btn btn-sm btn-secondary" onClick={reconnect}>
              <RefreshCw size={14} aria-hidden="true" />
              Retry Now
            </button>
          </div>
        )}
      </div>

      <footer className="tile-footer">
        <div className="tile-controls">
          <button
            type="button"
            className={`btn btn-sm ${isPaused ? 'btn-primary' : 'btn-secondary'}`}
            onClick={() => void onTogglePause(stream.id, !isPaused)}
            aria-label={isPaused ? 'Play stream' : 'Pause stream'}
            title={isPaused ? 'Play' : 'Pause'}
          >
            {isPaused ? <Play size={14} aria-hidden="true" /> : <Pause size={14} aria-hidden="true" />}
            <span>{isPaused ? 'Play' : 'Pause'}</span>
          </button>

          <button
            type="button"
            className="icon-btn"
            onClick={reconnect}
            aria-label="Reconnect stream"
            title="Reconnect WebSocket"
          >
            <RefreshCw size={15} aria-hidden="true" />
          </button>

          <button
            type="button"
            className="icon-btn"
            onClick={handleSnapshot}
            disabled={!hasFrame}
            aria-label="Capture snapshot"
            title="Save PNG snapshot"
          >
            <Camera size={15} aria-hidden="true" />
          </button>

          <button
            type="button"
            className="icon-btn"
            onClick={() => onToggleExpand(stream.id)}
            aria-label={isExpanded ? 'Exit focus view' : 'Focus stream'}
            title={isExpanded ? 'Restore grid' : 'Focus view'}
          >
            {isExpanded ? <Minimize2 size={15} aria-hidden="true" /> : <Maximize2 size={15} aria-hidden="true" />}
          </button>
        </div>

        <div className="tile-telemetry">
          <span>{stats.fps.toFixed(0)} FPS</span>
          <span>{stats.bitrateKbps.toFixed(0)} kbps</span>
          <span>{formatUptime(stats.uptimeSec)}</span>
          <button
            type="button"
            className="icon-btn icon-btn-danger"
            onClick={() => void onRemove(stream.id)}
            aria-label="Remove stream"
            title="Remove stream"
          >
            <Trash2 size={15} aria-hidden="true" />
          </button>
        </div>
      </footer>
    </article>
  );
}
