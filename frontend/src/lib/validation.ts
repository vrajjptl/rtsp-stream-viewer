export function validateRtspUrl(raw: string): { valid: boolean; normalized: string; error?: string } {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { valid: false, normalized: trimmed, error: 'Please enter an RTSP stream URL.' };
  }
  if (/\s/.test(trimmed)) {
    return {
      valid: false,
      normalized: trimmed,
      error: 'RTSP URL cannot contain spaces or line breaks.',
    };
  }
  if (!/^rtsps?:\/\//i.test(trimmed)) {
    return {
      valid: false,
      normalized: trimmed,
      error: 'URL must start with rtsp:// or rtsps://.',
    };
  }

  try {
    // URL constructor supports custom schemes for host/port parsing in modern browsers.
    const parsed = new URL(trimmed);
    if (!parsed.hostname) {
      return { valid: false, normalized: trimmed, error: 'RTSP URL is missing a hostname or IP.' };
    }
    if (parsed.port) {
      const portNum = Number(parsed.port);
      if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
        return { valid: false, normalized: trimmed, error: 'Port number must be between 1 and 65535.' };
      }
    }
  } catch {
    return { valid: false, normalized: trimmed, error: 'Invalid RTSP URL format.' };
  }

  return { valid: true, normalized: trimmed };
}

export function formatUptime(totalSec: number): string {
  if (!totalSec || totalSec < 0) return '00:00';
  const hrs = Math.floor(totalSec / 3600);
  const mins = Math.floor((totalSec % 3600) / 60);
  const secs = Math.floor(totalSec % 60);
  const pad = (n: number) => String(n).padStart(2, '0');
  return hrs > 0 ? `${pad(hrs)}:${pad(mins)}:${pad(secs)}` : `${pad(mins)}:${pad(secs)}`;
}
