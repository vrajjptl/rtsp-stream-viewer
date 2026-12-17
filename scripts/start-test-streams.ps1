# Publishes 3 local test RTSP streams to a running MediaMTX instance on localhost:8554.
# Usage: .\scripts\start-test-streams.ps1

$ErrorActionPreference = "Stop"

$streams = @(
    @{ Name = "cam1"; Filter = "testsrc2=size=1280x720:rate=24" },
    @{ Name = "cam2"; Filter = "smptehdbars=size=1280x720:rate=24" },
    @{ Name = "cam3"; Filter = "mandelbrot=size=1280x720:rate=20" }
)

$jobs = @()
foreach ($s in $streams) {
    $url = "rtsp://localhost:8554/$($s.Name)"
    Write-Host "Starting publisher for $url"
    $proc = Start-Process -FilePath "ffmpeg" -NoNewWindow -PassThru -ArgumentList @(
        "-re", "-f", "lavfi", "-i", $s.Filter,
        "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-g", "30",
        "-pix_fmt", "yuv420p", "-rtsp_transport", "tcp", "-f", "rtsp", $url
    )
    $jobs += $proc
}

Write-Host "Press Ctrl+C to stop all test stream publishers."
try {
    Wait-Process -Id ($jobs | ForEach-Object { $_.Id })
} finally {
    foreach ($p in $jobs) {
        if (-not $p.HasExited) {
            Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
        }
    }
}
