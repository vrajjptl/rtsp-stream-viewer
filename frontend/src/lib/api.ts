import type { StreamInfo } from '../types/stream';

const API_OVERRIDE_KEY = 'rtsp_viewer_api_base_url';
const envApiBase = ((import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim() ?? '').replace(/\/+$/, '');

export function getApiBaseUrl(): string {
  try {
    const override = localStorage.getItem(API_OVERRIDE_KEY)?.trim() ?? '';
    if (override) {
      return override.replace(/\/+$/, '');
    }
  } catch {
    // Ignore storage access errors
  }
  return envApiBase;
}

export function setApiBaseUrl(url: string): string {
  const trimmed = url.trim().replace(/\/+$/, '');
  if (trimmed && !/^https?:\/\//i.test(trimmed)) {
    throw new Error('Backend URL must start with http:// or https://');
  }
  try {
    if (trimmed) {
      localStorage.setItem(API_OVERRIDE_KEY, trimmed);
    } else {
      localStorage.removeItem(API_OVERRIDE_KEY);
    }
  } catch {
    // Ignore storage access errors
  }
  return getApiBaseUrl();
}

export function buildStreamWsUrl(streamId: string): string {
  const path = `/ws/streams/${encodeURIComponent(streamId)}`;
  const apiBase = getApiBaseUrl();
  if (apiBase) {
    const wsBase = apiBase.replace(/^https:\/\//i, 'wss://').replace(/^http:\/\//i, 'ws://');
    return `${wsBase}${path}`;
  }
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}${path}`;
}

async function parseJson<T>(res: Response): Promise<T> {
  const contentType = res.headers.get('content-type')?.toLowerCase() ?? '';
  const text = await res.text();
  if (contentType.includes('text/html') || /^\s*<!doctype|^\s*<html/i.test(text)) {
    throw new Error(
      'No Go backend responded at this origin (received HTML instead of JSON). Configure your Go backend URL via Backend Settings or VITE_API_BASE_URL.'
    );
  }
  try {
    return JSON.parse(text) as T;
  } catch {
    throw new Error(`Invalid JSON response from backend (${res.status} ${res.statusText})`);
  }
}

async function parseError(res: Response): Promise<string> {
  try {
    const text = await res.text();
    const body = JSON.parse(text) as { error?: string };
    if (body?.error) return body.error;
  } catch {
    // Fall back to HTTP status text
  }
  return `Request failed (${res.status} ${res.statusText})`;
}

export async function checkHealth(): Promise<boolean> {
  try {
    const res = await fetch(`${getApiBaseUrl()}/health`);
    if (!res.ok) return false;
    const data = await parseJson<{ status?: string }>(res);
    return data?.status === 'ok';
  } catch {
    return false;
  }
}

export async function fetchStreams(): Promise<StreamInfo[]> {
  const res = await fetch(`${getApiBaseUrl()}/api/streams`);
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = await parseJson<{ streams?: StreamInfo[] }>(res);
  return data.streams ?? [];
}

export async function createStream(name: string, url: string): Promise<{ stream: StreamInfo; existed: boolean }> {
  const res = await fetch(`${getApiBaseUrl()}/api/streams`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: name.trim(), url: url.trim() }),
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  return parseJson<{ stream: StreamInfo; existed: boolean }>(res);
}

export async function deleteStream(id: string): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/streams/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  if (!res.ok && res.status !== 404) {
    throw new Error(await parseError(res));
  }
}

export async function pauseStream(id: string): Promise<StreamInfo> {
  const res = await fetch(`${getApiBaseUrl()}/api/streams/${encodeURIComponent(id)}/pause`, {
    method: 'POST',
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = await parseJson<{ stream: StreamInfo }>(res);
  return data.stream;
}

export async function resumeStream(id: string): Promise<StreamInfo> {
  const res = await fetch(`${getApiBaseUrl()}/api/streams/${encodeURIComponent(id)}/resume`, {
    method: 'POST',
  });
  if (!res.ok) {
    throw new Error(await parseError(res));
  }
  const data = await parseJson<{ stream: StreamInfo }>(res);
  return data.stream;
}
