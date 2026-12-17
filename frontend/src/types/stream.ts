export type StreamState =
  | 'idle'
  | 'connecting'
  | 'live'
  | 'paused'
  | 'reconnecting'
  | 'error';

export type GridLayout = 'auto' | '1x1' | '2x2' | '3x3';

export interface StreamStats {
  fps: number;
  bitrateKbps: number;
  framesSent: number;
  viewerCount: number;
  uptimeSec: number;
}

export interface StreamInfo {
  id: string;
  name: string;
  url: string;
  state: StreamState;
  paused: boolean;
  error?: string;
  createdAt: string;
  stats: StreamStats;
}

export interface WSMessage {
  type: 'status' | 'stats' | 'error' | 'pong';
  state?: StreamState;
  message?: string;
  stats?: StreamStats;
  timestamp: number;
}
