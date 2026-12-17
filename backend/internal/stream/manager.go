package stream

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rtsp-stream-viewer/internal/config"
)

var (
	ErrStreamNotFound  = errors.New("stream not found")
	ErrMaxStreamsLimit = errors.New("maximum number of concurrent streams reached")
)

// Subscriber receives video frames and status updates from a ManagedStream.
type Subscriber struct {
	Frames   chan []byte
	Messages chan WSMessage
	Done     chan struct{}

	paused    atomic.Bool
	closeOnce sync.Once
	onPause   func()
}

// SetPaused pauses or resumes frame delivery for this individual subscriber.
func (s *Subscriber) SetPaused(paused bool) {
	prev := s.paused.Swap(paused)
	if prev != paused && s.onPause != nil {
		s.onPause()
	}
}

// IsPaused reports whether this subscriber is individually paused.
func (s *Subscriber) IsPaused() bool {
	return s.paused.Load()
}

func (s *Subscriber) close() {
	s.closeOnce.Do(func() {
		close(s.Done)
	})
}

func (s *Subscriber) sendFrame(frame []byte) {
	if s.paused.Load() {
		return
	}
	select {
	case <-s.Done:
		return
	default:
	}

	// Non-blocking drop-oldest delivery keeps latency bounded under backpressure.
	select {
	case s.Frames <- frame:
	default:
		select {
		case <-s.Frames:
		default:
		}
		select {
		case s.Frames <- frame:
		default:
		}
	}
}

// SendMessage pushes a control or status message to this subscriber without blocking.
func (s *Subscriber) SendMessage(msg WSMessage) {
	select {
	case <-s.Done:
		return
	default:
	}

	select {
	case s.Messages <- msg:
	default:
		select {
		case <-s.Messages:
		default:
		}
		select {
		case s.Messages <- msg:
		default:
		}
	}
}

// ManagedStream coordinates a single FFmpeg worker and fans out frames to subscribers.
type ManagedStream struct {
	id        string
	name      string
	rawURL    string
	maskedURL string
	createdAt time.Time

	cfg    config.Config
	runner SourceRunner

	mu          sync.RWMutex
	state       State
	paused      bool
	lastErr     string
	lastFrame   []byte
	stats       Stats
	startedAt   time.Time
	lastActive  time.Time
	subscribers map[*Subscriber]struct{}

	notifyCh chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
}

// Manager maintains the registry of active RTSP streams.
type Manager struct {
	cfg     config.Config
	runner  SourceRunner
	mu      sync.RWMutex
	streams map[string]*ManagedStream
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// NewManager constructs a stream manager using the given config and SourceRunner.
func NewManager(cfg config.Config, runner SourceRunner) *Manager {
	if runner == nil {
		runner = NewFFmpegRunner(cfg.FFmpegPath)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		cfg:     cfg,
		runner:  runner,
		streams: make(map[string]*ManagedStream),
		ctx:     ctx,
		cancel:  cancel,
	}
}

// AddStream registers a new RTSP stream or returns the existing one if the URL matches.
func (m *Manager) AddStream(name, rawURL string) (*Info, bool, error) {
	normalizedURL, err := ValidateRTSPURL(rawURL)
	if err != nil {
		return nil, false, err
	}

	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = deriveStreamName(normalizedURL)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.streams {
		if existing.rawURL == normalizedURL {
			info := existing.snapshot()
			return &info, true, nil
		}
	}

	if len(m.streams) >= m.cfg.MaxStreams {
		return nil, false, fmt.Errorf("%w (%d)", ErrMaxStreamsLimit, m.cfg.MaxStreams)
	}

	id := newStreamID()
	sCtx, sCancel := context.WithCancel(m.ctx)
	now := time.Now().UTC()
	ms := &ManagedStream{
		id:          id,
		name:        cleanName,
		rawURL:      normalizedURL,
		maskedURL:   MaskCredentials(normalizedURL),
		createdAt:   now,
		cfg:         m.cfg,
		runner:      m.runner,
		state:       StateConnecting,
		lastActive:  now,
		subscribers: make(map[*Subscriber]struct{}),
		notifyCh:    make(chan struct{}, 1),
		ctx:         sCtx,
		cancel:      sCancel,
	}

	m.streams[id] = ms
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ms.runWorker()
	}()

	info := ms.snapshot()
	return &info, false, nil
}

// ListStreams returns a stable sorted snapshot of all registered streams.
func (m *Manager) ListStreams() []Info {
	m.mu.RLock()
	list := make([]*ManagedStream, 0, len(m.streams))
	for _, s := range m.streams {
		list = append(list, s)
	}
	m.mu.RUnlock()

	out := make([]Info, 0, len(list))
	for _, s := range list {
		out = append(out, s.snapshot())
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

// GetStream returns a snapshot of a stream by ID.
func (m *Manager) GetStream(id string) (*Info, error) {
	m.mu.RLock()
	s, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrStreamNotFound
	}
	info := s.snapshot()
	return &info, nil
}

// RemoveStream stops the stream worker, disconnects subscribers, and deletes it.
func (m *Manager) RemoveStream(id string) error {
	m.mu.Lock()
	s, ok := m.streams[id]
	if ok {
		delete(m.streams, id)
	}
	m.mu.Unlock()

	if !ok {
		return ErrStreamNotFound
	}

	s.stopAndCloseSubscribers()
	return nil
}

// PauseStream pauses a stream by ID, stopping FFmpeg until resumed.
func (m *Manager) PauseStream(id string) (*Info, error) {
	m.mu.RLock()
	s, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrStreamNotFound
	}
	info := s.setPaused(true)
	return &info, nil
}

// ResumeStream resumes a paused stream by ID.
func (m *Manager) ResumeStream(id string) (*Info, error) {
	m.mu.RLock()
	s, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrStreamNotFound
	}
	info := s.setPaused(false)
	return &info, nil
}

// Subscribe attaches a WebSocket subscriber to an existing stream.
func (m *Manager) Subscribe(id string) (*Subscriber, *Info, error) {
	m.mu.RLock()
	s, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return nil, nil, ErrStreamNotFound
	}

	sub := s.addSubscriber()
	info := s.snapshot()
	return sub, &info, nil
}

// Unsubscribe detaches a WebSocket subscriber from a stream.
func (m *Manager) Unsubscribe(id string, sub *Subscriber) {
	if sub == nil {
		return
	}
	m.mu.RLock()
	s, ok := m.streams[id]
	m.mu.RUnlock()
	if ok {
		s.removeSubscriber(sub)
		return
	}
	sub.close()
}

// Shutdown cancels all stream workers and waits for clean termination.
func (m *Manager) Shutdown() {
	m.cancel()
	m.mu.Lock()
	for _, s := range m.streams {
		s.stopAndCloseSubscribers()
	}
	m.streams = make(map[string]*ManagedStream)
	m.mu.Unlock()
	m.wg.Wait()
}

func (s *ManagedStream) snapshot() Info {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := s.stats
	stats.ViewerCount = len(s.subscribers)
	if !s.startedAt.IsZero() && s.state == StateLive {
		stats.UptimeSec = int64(time.Since(s.startedAt).Seconds())
	}

	return Info{
		ID:        s.id,
		Name:      s.name,
		URL:       s.maskedURL,
		State:     s.state,
		Paused:    s.paused,
		Error:     s.lastErr,
		CreatedAt: s.createdAt,
		Stats:     stats,
	}
}

func (s *ManagedStream) addSubscriber() *Subscriber {
	sub := &Subscriber{
		Frames:   make(chan []byte, 2),
		Messages: make(chan WSMessage, 16),
		Done:     make(chan struct{}),
		onPause:  s.poke,
	}

	s.mu.Lock()
	s.subscribers[sub] = struct{}{}
	s.lastActive = time.Now().UTC()
	state := s.state
	lastErr := s.lastErr
	lastFrame := s.lastFrame
	s.stats.ViewerCount = len(s.subscribers)
	s.mu.Unlock()

	sub.SendMessage(WSMessage{
		Type:      "status",
		State:     state,
		Message:   lastErr,
		Timestamp: time.Now().UnixMilli(),
	})
	if state == StateLive && len(lastFrame) > 0 {
		sub.sendFrame(lastFrame)
	}

	s.poke()
	return sub
}

func (s *ManagedStream) removeSubscriber(sub *Subscriber) {
	s.mu.Lock()
	delete(s.subscribers, sub)
	if len(s.subscribers) == 0 {
		s.lastActive = time.Now().UTC()
	}
	s.stats.ViewerCount = len(s.subscribers)
	s.mu.Unlock()

	sub.close()
	s.poke()
}

func (s *ManagedStream) setPaused(paused bool) Info {
	s.mu.Lock()
	s.paused = paused
	if paused {
		s.state = StatePaused
		s.lastErr = ""
		s.lastFrame = nil
		s.stats.FPS = 0
		s.stats.BitrateKbps = 0
		s.startedAt = time.Time{}
	} else {
		s.state = StateConnecting
		s.lastErr = ""
		s.lastActive = time.Now().UTC()
	}
	subs := s.copySubscribersLocked()
	state := s.state
	s.mu.Unlock()

	msg := WSMessage{
		Type:      "status",
		State:     state,
		Timestamp: time.Now().UnixMilli(),
	}
	for _, sub := range subs {
		sub.SendMessage(msg)
	}

	s.poke()
	return s.snapshot()
}

func (s *ManagedStream) stopAndCloseSubscribers() {
	s.cancel()
	s.mu.Lock()
	subs := s.copySubscribersLocked()
	s.subscribers = make(map[*Subscriber]struct{})
	s.mu.Unlock()

	for _, sub := range subs {
		sub.close()
	}
}

func (s *ManagedStream) copySubscribersLocked() []*Subscriber {
	subs := make([]*Subscriber, 0, len(s.subscribers))
	for sub := range s.subscribers {
		subs = append(subs, sub)
	}
	return subs
}

func (s *ManagedStream) poke() {
	select {
	case s.notifyCh <- struct{}{}:
	default:
	}
}

func (s *ManagedStream) shouldStream() (bool, State) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.paused {
		return false, StatePaused
	}

	activeViewers := 0
	for sub := range s.subscribers {
		if !sub.IsPaused() {
			activeViewers++
		}
	}

	if activeViewers > 0 {
		return true, StateConnecting
	}

	// Keep newly created streams warm until IdleTimeout so first viewer gets fast frames.
	if len(s.subscribers) == 0 && time.Since(s.lastActive) < s.cfg.IdleTimeout {
		return true, StateConnecting
	}

	return false, StateIdle
}

func (s *ManagedStream) setState(state State, errMsg string) {
	s.mu.Lock()
	changed := s.state != state || s.lastErr != errMsg
	s.state = state
	s.lastErr = errMsg
	if state == StateLive && s.startedAt.IsZero() {
		s.startedAt = time.Now().UTC()
	} else if state != StateLive {
		s.startedAt = time.Time{}
		s.lastFrame = nil
		s.stats.FPS = 0
		s.stats.BitrateKbps = 0
	}
	subs := s.copySubscribersLocked()
	s.mu.Unlock()

	if !changed {
		return
	}

	msgType := "status"
	if state == StateError && errMsg != "" {
		msgType = "error"
	}
	msg := WSMessage{
		Type:      msgType,
		State:     state,
		Message:   errMsg,
		Timestamp: time.Now().UnixMilli(),
	}
	for _, sub := range subs {
		sub.SendMessage(msg)
	}
}

func (s *ManagedStream) runWorker() {
	backoff := s.cfg.ReconnectBaseDelay

	for {
		if s.ctx.Err() != nil {
			return
		}

		run, targetState := s.shouldStream()
		if !run {
			s.setState(targetState, "")
			select {
			case <-s.ctx.Done():
				return
			case <-s.notifyCh:
				backoff = s.cfg.ReconnectBaseDelay
				continue
			}
		}

		s.setState(StateConnecting, "")
		err := s.runOnce()
		if s.ctx.Err() != nil {
			return
		}

		runAfter, stateAfter := s.shouldStream()
		if !runAfter {
			s.setState(stateAfter, "")
			continue
		}

		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		s.setState(StateReconnecting, errMsg)

		// Wait out backoff, or wake immediately if paused/resumed/cancelled.
		timer := time.NewTimer(backoff)
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return
		case <-s.notifyCh:
			timer.Stop()
			backoff = s.cfg.ReconnectBaseDelay
		case <-timer.C:
			backoff *= 2
			if backoff > s.cfg.ReconnectMaxDelay {
				backoff = s.cfg.ReconnectMaxDelay
			}
		}
	}
}

func (s *ManagedStream) runOnce() error {
	runCtx, cancelRun := context.WithCancel(s.ctx)
	defer cancelRun()

	// Monitor pause / all-viewers-idle transitions while FFmpeg is streaming.
	monitorDone := make(chan struct{})
	defer close(monitorDone)
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-monitorDone:
				return
			case <-runCtx.Done():
				return
			case <-s.notifyCh:
				if ok, _ := s.shouldStream(); !ok {
					cancelRun()
					return
				}
			case <-ticker.C:
				if ok, _ := s.shouldStream(); !ok {
					cancelRun()
					return
				}
			}
		}
	}()

	var (
		windowFrames atomic.Uint64
		windowBytes  atomic.Uint64
		totalFrames  atomic.Uint64
		liveMarked   atomic.Bool
	)

	statsDone := make(chan struct{})
	defer close(statsDone)
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-statsDone:
				return
			case <-runCtx.Done():
				return
			case <-ticker.C:
				frames := windowFrames.Swap(0)
				bytesCount := windowBytes.Swap(0)
				if !liveMarked.Load() {
					continue
				}

				s.mu.Lock()
				s.stats.FPS = float64(frames)
				s.stats.BitrateKbps = float64(bytesCount*8) / 1000.0
				s.stats.FramesSent = totalFrames.Load()
				s.stats.ViewerCount = len(s.subscribers)
				if !s.startedAt.IsZero() {
					s.stats.UptimeSec = int64(time.Since(s.startedAt).Seconds())
				}
				statsCopy := s.stats
				subs := s.copySubscribersLocked()
				s.mu.Unlock()

				msg := WSMessage{
					Type:      "stats",
					State:     StateLive,
					Stats:     &statsCopy,
					Timestamp: time.Now().UnixMilli(),
				}
				for _, sub := range subs {
					sub.SendMessage(msg)
				}
			}
		}
	}()

	opts := TranscodeOptions{
		FPS:            s.cfg.StreamFPS,
		MaxWidth:       s.cfg.StreamMaxWidth,
		JPEGQuality:    s.cfg.JPEGQuality,
		ConnectTimeout: s.cfg.ConnectTimeout,
	}

	return s.runner.Stream(runCtx, s.rawURL, opts, func(frame []byte) error {
		if runCtx.Err() != nil {
			return runCtx.Err()
		}
		if liveMarked.CompareAndSwap(false, true) {
			s.setState(StateLive, "")
		}

		windowFrames.Add(1)
		windowBytes.Add(uint64(len(frame)))
		totalFrames.Add(1)

		s.mu.Lock()
		s.lastFrame = frame
		subs := s.copySubscribersLocked()
		s.mu.Unlock()

		for _, sub := range subs {
			sub.sendFrame(frame)
		}
		return nil
	})
}

func newStreamID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("stream-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func deriveStreamName(rtspURL string) string {
	trimmed := strings.TrimPrefix(rtspURL, "rtsps://")
	trimmed = strings.TrimPrefix(trimmed, "rtsp://")
	if idx := strings.Index(trimmed, "@"); idx != -1 {
		trimmed = trimmed[idx+1:]
	}
	if len(trimmed) > 48 {
		return trimmed[:48]
	}
	return trimmed
}
