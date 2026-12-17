import { useEffect, useState, type FormEvent } from 'react';
import { Server, X, AlertCircle } from 'lucide-react';
import { getApiBaseUrl, setApiBaseUrl } from '../lib/api';

interface BackendSettingsModalProps {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}

export function BackendSettingsModal({ open, onClose, onSaved }: BackendSettingsModalProps) {
  const [url, setUrl] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (open) {
      setUrl(getApiBaseUrl());
      setError('');
    }
  }, [open]);

  if (!open) return null;

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      setApiBaseUrl(url);
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Invalid backend URL');
    }
  };

  const handleReset = () => {
    setApiBaseUrl('');
    setUrl(getApiBaseUrl());
    onSaved();
    onClose();
  };

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-labelledby="backend-settings-title">
      <div className="modal-card">
        <div className="modal-header">
          <div className="modal-title-row">
            <Server size={18} aria-hidden="true" />
            <h2 id="backend-settings-title">Go Backend Connection</h2>
          </div>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="Close backend settings">
            <X size={18} aria-hidden="true" />
          </button>
        </div>

        <form className="modal-body" onSubmit={handleSubmit}>
          <p>
            Enter the base URL of your running Go + FFmpeg backend (for example{' '}
            <code>https://your-backend.onrender.com</code> or <code>http://localhost:8080</code>). Leave blank to use
            the default build-time origin.
          </p>

          <label htmlFor="backend-url-input" className="sr-only">
            Go Backend URL
          </label>
          <input
            id="backend-url-input"
            type="url"
            className="modal-input"
            value={url}
            onChange={(e) => {
              setUrl(e.target.value);
              if (error) setError('');
            }}
            placeholder="https://rtsp-stream-backend.onrender.com"
            spellCheck={false}
          />

          {error && (
            <div className="form-error" role="alert">
              <AlertCircle size={15} aria-hidden="true" />
              <span>{error}</span>
            </div>
          )}

          <div className="modal-actions">
            <button type="button" className="btn btn-sm btn-secondary" onClick={handleReset}>
              Reset Default
            </button>
            <button type="submit" className="btn btn-sm btn-primary">
              Save &amp; Reconnect
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
