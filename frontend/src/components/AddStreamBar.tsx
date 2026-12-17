import { useState, type FormEvent } from 'react';
import { Plus, Radio, AlertCircle } from 'lucide-react';
import { validateRtspUrl } from '../lib/validation';

interface AddStreamBarProps {
  onAdd: (name: string, url: string) => Promise<void>;
  disabled?: boolean;
}

const SAMPLE_PRESETS = [
  { label: 'Local Cam 1', url: 'rtsp://localhost:8554/cam1' },
  { label: 'Local Cam 2', url: 'rtsp://localhost:8554/cam2' },
  { label: 'Local Cam 3', url: 'rtsp://localhost:8554/cam3' },
];

export function AddStreamBar({ onAdd, disabled = false }: AddStreamBarProps) {
  const [url, setUrl] = useState('');
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');

    const check = validateRtspUrl(url);
    if (!check.valid) {
      setError(check.error ?? 'Invalid RTSP URL.');
      return;
    }

    setSubmitting(true);
    try {
      await onAdd(name.trim(), check.normalized);
      setUrl('');
      setName('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to add stream.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="add-stream-panel" aria-label="Add RTSP Stream">
      <form className="add-stream-form" onSubmit={handleSubmit} noValidate>
        <div className="input-group input-url">
          <label htmlFor="rtsp-url-input" className="sr-only">
            RTSP Stream URL
          </label>
          <Radio className="input-icon" size={16} aria-hidden="true" />
          <input
            id="rtsp-url-input"
            type="url"
            value={url}
            onChange={(e) => {
              setUrl(e.target.value);
              if (error) setError('');
            }}
            placeholder="rtsp://username:password@host:554/stream"
            disabled={submitting || disabled}
            autoComplete="off"
            spellCheck={false}
          />
        </div>

        <div className="input-group input-name">
          <label htmlFor="rtsp-name-input" className="sr-only">
            Stream Label (optional)
          </label>
          <input
            id="rtsp-name-input"
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Label (optional, e.g. Gate Cam)"
            maxLength={48}
            disabled={submitting || disabled}
          />
        </div>

        <button type="submit" className="btn btn-primary" disabled={submitting || disabled}>
          <Plus size={16} aria-hidden="true" />
          <span>{submitting ? 'Connecting...' : 'Add Stream'}</span>
        </button>
      </form>

      <div className="presets-row">
        <span className="presets-label">Quick fill (MediaMTX local):</span>
        <div className="presets-chips">
          {SAMPLE_PRESETS.map((preset) => (
            <button
              key={preset.url}
              type="button"
              className="chip-btn"
              onClick={() => {
                setUrl(preset.url);
                if (!name) setName(preset.label);
                setError('');
              }}
            >
              {preset.label}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <div className="form-error" role="alert">
          <AlertCircle size={15} aria-hidden="true" />
          <span>{error}</span>
        </div>
      )}
    </section>
  );
}
