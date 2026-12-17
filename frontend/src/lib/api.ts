import type { StreamInfo } from '../types/stream';

const rawApiBase = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim() ?? '';
const API_BASE = rawApiBase.replace(/\/+$/, '');

export function getApiBaseUrl(): string {
  return API_BASE;
}

export function buildStreamWsUrl(streamId: string): string {
  const path = `/ws/streams/${encodeURIComponent(streamId)}`;
  if (API_BASE) {
    const wsBase = API_BASE.replace(/^https:\/\//i, 'wss://').replace(/^http:\/\//i, 'ws://');
    return `${wsBase}${path}`;
  }
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}${path}`;
}

async function parseError(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as { error?: string };
    if (body?.error) return body.error;
  } catch {
    // Fall back to HTTP status text
  }
  return `Request failed (${res.status} ${res.statusText})`;
}

export async function checkHealth(): Promise<boolean> {
  try {
    const res = await fetch(`${API_BASE}/health`);
    return res.ok;
  } catch {
    return false;
  }
}

export async function fetchStreams(): Promise<StreamInfo[]> {
  const res = await fetch(`${API_BASE}/api/streams`);
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = (await res.json()) as { streams?: StreamInfo[] };
  return data.streams ?? [];
}

export async function createStream(name: string, url: string): Promise<{ stream: StreamInfo; existed: boolean }> {
  const res = await fetch(`${API_BASE}/api/streams`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: name.trim(), url: url.trim() }),
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  return (await res.json()) as { stream: StreamInfo; existed: boolean };
}

export async function deleteStream(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/api/streams/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  if (!res.ok && res.status !== 404) {
    throw new Error(await parseError(res));
  }
}

export async function pauseStream(id: string): Promise<StreamInfo> {
  const res = await fetch(`${API_BASE}/api/streams/${encodeURIComponent(id)}/pause`, {
    method: 'POST',
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = (await res.json()) as { stream: StreamInfo };
  return data.stream;
}

export async function resumeStream(id: string): Promise<StreamInfo> {
  const res = await fetch(`${API_BASE}/api/streams/${encodeURIComponent(id)}/resume`, {
    method: 'POST',
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = (await res.json()) as { stream: StreamInfo };
  return data.stream;
}
