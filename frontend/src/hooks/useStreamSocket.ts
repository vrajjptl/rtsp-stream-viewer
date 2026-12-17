import { useCallback, useEffect, useRef, useState } from 'react';
import { buildStreamWsUrl } from '../lib/api';
import type { StreamState, StreamStats, WSMessage } from '../types/stream';

interface UseStreamSocketOptions {
  streamId: string;
  initialState: StreamState;
  initialStats: StreamStats;
  paused: boolean;
  canvasRef: React.RefObject<HTMLCanvasElement | null>;
}

interface UseStreamSocketResult {
  state: StreamState;
  stats: StreamStats;
  errorMessage: string;
  hasFrame: boolean;
  resolution: { width: number; height: number } | null;
  reconnect: () => void;
}

export function useStreamSocket({
  streamId,
  initialState,
  initialStats,
  paused,
  canvasRef,
}: UseStreamSocketOptions): UseStreamSocketResult {
  const [state, setState] = useState<StreamState>(initialState);
  const [stats, setStats] = useState<StreamStats>(initialStats);
  const [errorMessage, setErrorMessage] = useState<string>('');
  const [hasFrame, setHasFrame] = useState<boolean>(false);
  const [resolution, setResolution] = useState<{ width: number; height: number } | null>(null);
  const [connectSeq, setConnectSeq] = useState<number>(0);

  const wsRef = useRef<WebSocket | null>(null);
  const pausedRef = useRef<boolean>(paused);
  const pendingBlobRef = useRef<Blob | null>(null);
  const decodingRef = useRef<boolean>(false);

  pausedRef.current = paused;

  const drawLatestFrame = useCallback(async () => {
    if (decodingRef.current || pausedRef.current) return;
    const blob = pendingBlobRef.current;
    const canvas = canvasRef.current;
    if (!blob || !canvas) return;

    pendingBlobRef.current = null;
    decodingRef.current = true;

    try {
      if (typeof createImageBitmap === 'function') {
        const bitmap = await createImageBitmap(blob);
        try {
          if (canvas.width !== bitmap.width || canvas.height !== bitmap.height) {
            canvas.width = bitmap.width;
            canvas.height = bitmap.height;
            setResolution({ width: bitmap.width, height: bitmap.height });
          }
          const ctx = canvas.getContext('2d');
          if (ctx) {
            ctx.drawImage(bitmap, 0, 0);
            setHasFrame(true);
          }
        } finally {
          bitmap.close();
        }
      } else {
        const url = URL.createObjectURL(blob);
        try {
          const img = await new Promise<HTMLImageElement>((resolve, reject) => {
            const el = new Image();
            el.onload = () => resolve(el);
            el.onerror = () => reject(new Error('Failed to decode JPEG frame'));
            el.src = url;
          });
          if (canvas.width !== img.naturalWidth || canvas.height !== img.naturalHeight) {
            canvas.width = img.naturalWidth;
            canvas.height = img.naturalHeight;
            setResolution({ width: img.naturalWidth, height: img.naturalHeight });
          }
          const ctx = canvas.getContext('2d');
          if (ctx) {
            ctx.drawImage(img, 0, 0);
            setHasFrame(true);
          }
        } finally {
          URL.revokeObjectURL(url);
        }
      }
    } catch {
      // Ignore transient corrupted frames
    } finally {
      decodingRef.current = false;
      if (pendingBlobRef.current && !pausedRef.current) {
        requestAnimationFrame(() => {
          void drawLatestFrame();
        });
      }
    }
  }, [canvasRef]);

  useEffect(() => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ action: paused ? 'pause' : 'resume' }));
    }
    if (paused) {
      pendingBlobRef.current = null;
      setState('paused');
    } else if (state === 'paused') {
      setState('connecting');
    }
  }, [paused]);

  useEffect(() => {
    let unmounted = false;
    let retryTimer: number | null = null;
    let attempt = 0;

    const connect = () => {
      if (unmounted) return;
      const url = buildStreamWsUrl(streamId);
      const ws = new WebSocket(url);
      ws.binaryType = 'blob';
      wsRef.current = ws;

      ws.onopen = () => {
        if (unmounted) {
          ws.close();
          return;
        }
        attempt = 0;
        setErrorMessage('');
        if (pausedRef.current) {
          ws.send(JSON.stringify({ action: 'pause' }));
          setState('paused');
        }
      };

      ws.onmessage = (event) => {
        if (unmounted) return;
        if (typeof event.data === 'string') {
          try {
            const msg = JSON.parse(event.data) as WSMessage;
            if (msg.type === 'stats' && msg.stats) {
              setStats(msg.stats);
              if (!pausedRef.current) {
                setState('live');
              }
            } else if (msg.type === 'status' || msg.type === 'error') {
              if (msg.state) {
                setState(pausedRef.current && msg.state !== 'error' ? 'paused' : msg.state);
              }
              setErrorMessage(msg.message ?? '');
            }
          } catch {
            // Ignore malformed control frames
          }
          return;
        }

        if (event.data instanceof Blob && !pausedRef.current) {
          pendingBlobRef.current = event.data;
          setState('live');
          setErrorMessage('');
          void drawLatestFrame();
        }
      };

      ws.onerror = () => {
        if (unmounted) return;
        setErrorMessage('WebSocket connection failed. Retrying...');
      };

      ws.onclose = () => {
        if (unmounted) return;
        if (wsRef.current === ws) {
          wsRef.current = null;
        }
        if (pausedRef.current) {
          return;
        }
        attempt += 1;
        const delayMs = Math.min(1500 * Math.pow(2, attempt - 1), 15000);
        setState('reconnecting');
        setErrorMessage((prev) => prev || 'Disconnected from stream server. Reconnecting...');
        retryTimer = window.setTimeout(connect, delayMs);
      };
    };

    connect();

    return () => {
      unmounted = true;
      if (retryTimer !== null) {
        window.clearTimeout(retryTimer);
      }
      pendingBlobRef.current = null;
      if (wsRef.current) {
        wsRef.current.close();
        wsRef.current = null;
      }
    };
  }, [streamId, connectSeq, drawLatestFrame]);

  const reconnect = useCallback(() => {
    setErrorMessage('');
    setState(pausedRef.current ? 'paused' : 'connecting');
    setConnectSeq((prev) => prev + 1);
  }, []);

  return {
    state,
    stats,
    errorMessage,
    hasFrame,
    resolution,
    reconnect,
  };
}
