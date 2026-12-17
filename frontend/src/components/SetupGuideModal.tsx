import { X, Terminal } from 'lucide-react';

interface SetupGuideModalProps {
  open: boolean;
  onClose: () => void;
}

export function SetupGuideModal({ open, onClose }: SetupGuideModalProps) {
  if (!open) return null;

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-labelledby="setup-guide-title">
      <div className="modal-card">
        <div className="modal-header">
          <div className="modal-title-row">
            <Terminal size={18} aria-hidden="true" />
            <h2 id="setup-guide-title">Local Test RTSP Streams (MediaMTX + FFmpeg)</h2>
          </div>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="Close guide">
            <X size={18} aria-hidden="true" />
          </button>
        </div>

        <div className="modal-body">
          <p>
            Start the local MediaMTX broker and test pattern streams using Docker Compose from the repository root:
          </p>
          <pre className="code-block">docker compose up -d mediamtx publisher-cam1 publisher-cam2 publisher-cam3</pre>

          <p>Or publish a local test stream directly with FFmpeg to MediaMTX:</p>
          <pre className="code-block">
            {`ffmpeg -re -f lavfi -i testsrc=size=1280x720:rate=24 \\
  -c:v libx264 -preset ultrafast -tune zerolatency \\
  -f rtsp rtsp://localhost:8554/cam1`}
          </pre>

          <p>Then add any of these URLs in the stream bar above:</p>
          <ul className="url-list">
            <li>
              <code>rtsp://localhost:8554/cam1</code> (SMPTE test pattern with clock)
            </li>
            <li>
              <code>rtsp://localhost:8554/cam2</code> (Color bars)
            </li>
            <li>
              <code>rtsp://localhost:8554/cam3</code> (Animated Mandelbrot)
            </li>
          </ul>
        </div>
      </div>
    </div>
  );
}
