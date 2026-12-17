import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import App from './App';
import { validateRtspUrl, formatUptime } from './lib/validation';

class MockWebSocket {
  static OPEN = 1;
  readyState = MockWebSocket.OPEN;
  binaryType = 'blob';
  onopen: (() => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: (() => void) | null = null;
  sent: string[] = [];

  constructor(_url: string) {
    setTimeout(() => {
      this.onopen?.();
    }, 0);
  }

  send(data: string) {
    this.sent.push(data);
  }

  close() {
    this.readyState = 3;
  }
}

describe('validation helpers', () => {
  it('accepts valid rtsp and rtsps URLs', () => {
    expect(validateRtspUrl('rtsp://localhost:8554/cam1').valid).toBe(true);
    expect(validateRtspUrl('rtsps://user:pass@10.0.0.10:322/live').valid).toBe(true);
  });

  it('rejects non-rtsp URLs and whitespace', () => {
    expect(validateRtspUrl('').valid).toBe(false);
    expect(validateRtspUrl('http://localhost:8080/video').valid).toBe(false);
    expect(validateRtspUrl('rtsp://localhost/cam 1').valid).toBe(false);
  });

  it('formats uptime cleanly', () => {
    expect(formatUptime(65)).toBe('01:05');
    expect(formatUptime(3661)).toBe('01:01:01');
  });
});

describe('App stream lifecycle', () => {
  const originalFetch = globalThis.fetch;
  const originalWS = globalThis.WebSocket;

  beforeEach(() => {
    localStorage.clear();
    globalThis.WebSocket = MockWebSocket as unknown as typeof WebSocket;
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    globalThis.WebSocket = originalWS;
    vi.restoreAllMocks();
  });

  it('validates input and adds/pauses/removes a stream', async () => {
    const mockStream = {
      id: 'abc123',
      name: 'Gate Cam',
      url: 'rtsp://localhost:8554/cam1',
      state: 'connecting',
      paused: false,
      createdAt: new Date().toISOString(),
      stats: { fps: 0, bitrateKbps: 0, framesSent: 0, viewerCount: 1, uptimeSec: 0 },
    };

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url.endsWith('/health')) {
        return new Response(JSON.stringify({ status: 'ok' }), { status: 200 });
      }
      if (url.endsWith('/api/streams') && method === 'GET') {
        return new Response(JSON.stringify({ streams: [] }), { status: 200 });
      }
      if (url.endsWith('/api/streams') && method === 'POST') {
        return new Response(JSON.stringify({ stream: mockStream, existed: false }), { status: 201 });
      }
      if (url.endsWith('/pause') && method === 'POST') {
        return new Response(
          JSON.stringify({ stream: { ...mockStream, paused: true, state: 'paused' } }),
          { status: 200 }
        );
      }
      if (url.endsWith(`/api/streams/${mockStream.id}`) && method === 'DELETE') {
        return new Response(null, { status: 204 });
      }
      return new Response('{}', { status: 404 });
    }) as unknown as typeof fetch;

    render(<App />);

    await waitFor(() => {
      expect(screen.getByText('No live streams added yet')).toBeInTheDocument();
    });

    const urlInput = screen.getByLabelText('RTSP Stream URL');
    const nameInput = screen.getByLabelText('Stream Label (optional)');
    const addBtn = screen.getByRole('button', { name: /Add Stream/i });

    // Invalid URL shows validation error
    fireEvent.change(urlInput, { target: { value: 'https://example.com/bad' } });
    fireEvent.click(addBtn);
    expect(await screen.findByRole('alert')).toHaveTextContent(/rtsp:\/\/ or rtsps:\/\//i);

    // Valid URL adds stream tile
    fireEvent.change(urlInput, { target: { value: 'rtsp://localhost:8554/cam1' } });
    fireEvent.change(nameInput, { target: { value: 'Gate Cam' } });
    fireEvent.click(addBtn);

    expect(await screen.findByText('Gate Cam')).toBeInTheDocument();

    // Pause stream
    fireEvent.click(screen.getByRole('button', { name: 'Pause stream' }));
    expect(await screen.findByText('Stream Paused')).toBeInTheDocument();

    // Remove stream
    fireEvent.click(screen.getByRole('button', { name: 'Remove stream' }));
    await waitFor(() => {
      expect(screen.queryByText('Gate Cam')).not.toBeInTheDocument();
    });
  });

  it('shows a clear configuration message when API routes return HTML', async () => {
    globalThis.fetch = vi.fn(async () => {
      return new Response('<!doctype html><html><body>SPA</body></html>', {
        status: 200,
        headers: { 'Content-Type': 'text/html' },
      });
    }) as unknown as typeof fetch;

    render(<App />);

    expect(await screen.findByRole('alert')).toHaveTextContent(
      /received HTML instead of JSON/i
    );
    expect(screen.getByText('Backend Offline')).toBeInTheDocument();
  });
});
