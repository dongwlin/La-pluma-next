package usecase

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type PreviewLiveState struct {
	Reachable       bool           `json:"reachable"`
	ServerRunning   bool           `json:"serverRunning"`
	Managed         bool           `json:"managed"`
	WeakCredentials bool           `json:"weakCredentials"`
	Devices         []string       `json:"devices"`
	Viewers         int            `json:"viewers"`
	DeviceViewers   map[string]int `json:"deviceViewers,omitempty"`
	Port            int            `json:"port"`
	SignalingUrl    string         `json:"signalingUrl"`
	Note            string         `json:"note,omitempty"`
}

type PreviewProtocol struct {
	Websocket       string         `json:"websocket"`
	ConnectMessage  map[string]any `json:"connectMessage"`
	RequestOffer    map[string]any `json:"requestOfferPayload"`
	CandidatePolicy string         `json:"candidatePolicy"`
}

type PreviewTicket struct {
	Token       string `json:"token"`
	ExpiresInMs int    `json:"expiresInMs"`
	Websocket   string `json:"websocket"`
	DeviceID    string `json:"deviceId,omitempty"`
}

type PreviewIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type PreviewSnapshotState struct {
	Available  bool          `json:"available"`
	CapturedAt *string       `json:"capturedAt"`
	Width      *int          `json:"width,omitempty"`
	Height     *int          `json:"height,omitempty"`
	Fresh      bool          `json:"fresh"`
	Error      *PreviewIssue `json:"error,omitempty"`
}

type PreviewState struct {
	DefaultMode             string               `json:"defaultMode"`
	SnapshotIntervalSeconds int                  `json:"snapshotIntervalSeconds"`
	Snapshot                PreviewSnapshotState `json:"snapshot"`
	Live                    PreviewLiveState     `json:"live"`
	Protocol                PreviewProtocol      `json:"protocol"`
	FrameUrl                string               `json:"frameUrl"`
	TicketTtlMs             int                  `json:"ticketTtlMs"`
}

type PreviewTicketRequest struct {
	DeviceID string
	ADBPath  string
	Address  string
}

type PreviewLivePort interface {
	Status(ctx context.Context) PreviewLiveState
	IssueTicket(ctx context.Context, request PreviewTicketRequest, ttl time.Duration) (PreviewTicket, *fault.Error)
	Close()
}

type PreviewDevicePort interface {
	Screenshot(ctx context.Context, profileID string) ([]byte, *fault.Error)
	Reconciled() bool
	PreviewConnection(ctx context.Context, profileID string) (string, string, *fault.Error)
}

type previewSnapshotCache struct {
	data       []byte
	capturedAt int64
	width      *int
	height     *int
	errCode    string
	errMessage string
}

type PreviewService struct {
	store  SettingsRepository
	live   PreviewLivePort
	device PreviewDevicePort
	clock  clock.Clock
	logger *slog.Logger

	mu          sync.Mutex
	snapshot    previewSnapshotCache
	lastAttempt time.Time
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	started     bool
	lastProfile string
}

const previewTicketTTL = 15 * time.Second

func NewPreviewService(store SettingsRepository, live PreviewLivePort, c clock.Clock, logger *slog.Logger) *PreviewService {
	return &PreviewService{store: store, live: live, clock: c, logger: logger}
}

func (s *PreviewService) SetDevicePort(device PreviewDevicePort) {
	s.device = device
}

func (s *PreviewService) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.wg.Add(1)
	s.mu.Unlock()
	go s.runSnapshotLoop()
}

func (s *PreviewService) Close() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	if s.live != nil {
		s.live.Close()
	}
}

func (s *PreviewService) config(ctx context.Context) PreviewConfig {
	if s.store == nil {
		return DefaultPreviewConfig()
	}
	record, found, err := s.store.GetSetting(ctx, "preview")
	if err != nil || !found {
		return DefaultPreviewConfig()
	}
	raw, ok := decodeNotificationDocument(record)
	if !ok {
		return DefaultPreviewConfig()
	}
	return previewConfigFromDocument(raw)
}

func (s *PreviewService) runSnapshotLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.snapshotTick(s.ctx)
		}
	}
}

func (s *PreviewService) snapshotTick(ctx context.Context) {
	if s.device == nil || !s.device.Reconciled() {
		return
	}
	config := s.config(ctx)
	interval := time.Duration(config.SnapshotIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 10 * time.Second
	}
	now := s.clock.Now()
	s.mu.Lock()
	last := s.lastAttempt
	s.mu.Unlock()
	if !last.IsZero() && now.Sub(last) < interval {
		return
	}
	s.mu.Lock()
	s.lastAttempt = now
	s.mu.Unlock()
	profileID := ""
	data, captureErr := s.device.Screenshot(ctx, profileID)
	if captureErr != nil {
		s.mu.Lock()
		s.snapshot.errCode = captureErr.Code
		s.snapshot.errMessage = captureErr.Title
		s.mu.Unlock()
		return
	}
	width, height := pngDimensions(data)
	capturedAt := clock.NowMillis(s.clock)
	s.mu.Lock()
	s.snapshot = previewSnapshotCache{
		data: append([]byte(nil), data...), capturedAt: capturedAt, width: width, height: height,
	}
	s.lastProfile = profileID
	s.mu.Unlock()
}

func (s *PreviewService) SnapshotFrame(ctx context.Context, profileID string) ([]byte, *fault.Error) {
	_ = ctx
	_ = profileID
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.snapshot.data) == 0 {
		return nil, fault.Unavailable("preview.snapshot_unavailable", "快照尚未就绪", "设备对账后服务端将按间隔生成快照")
	}
	return append([]byte(nil), s.snapshot.data...), nil
}

func (s *PreviewService) Status(ctx context.Context) PreviewState {
	config := s.config(ctx)
	now := clock.NowMillis(s.clock)
	intervalMs := int64(config.SnapshotIntervalSeconds) * 1000
	s.mu.Lock()
	cache := s.snapshot
	s.mu.Unlock()
	snapshot := PreviewSnapshotState{Available: len(cache.data) > 0}
	if cache.capturedAt > 0 {
		captured := isoMillis(cache.capturedAt)
		snapshot.CapturedAt = &captured
		snapshot.Width = cloneIntPtr(cache.width)
		snapshot.Height = cloneIntPtr(cache.height)
		snapshot.Fresh = now-cache.capturedAt <= intervalMs*2
	}
	if cache.errCode != "" {
		snapshot.Error = &PreviewIssue{Code: cache.errCode, Message: cache.errMessage}
	}
	live := PreviewLiveState{Devices: []string{}}
	if s.live != nil {
		live = s.live.Status(ctx)
		if live.Devices == nil {
			live.Devices = []string{}
		}
	}
	return PreviewState{
		DefaultMode: config.DefaultMode, SnapshotIntervalSeconds: config.SnapshotIntervalSeconds,
		Snapshot: snapshot, Live: live,
		Protocol: PreviewProtocol{
			Websocket:       "/webrtc-signaling/connect_client?token=",
			ConnectMessage:  map[string]any{"message_type": "connect", "device_id": "mumu-la-pluma"},
			RequestOffer:    map[string]any{"type": "request-offer", "ip_preference": "ipv4"},
			CandidatePolicy: "relay preferred / ipv4",
		},
		FrameUrl: "/api/device/screenshot?source=preview", TicketTtlMs: int(previewTicketTTL / time.Millisecond),
	}
}

func (s *PreviewService) IssueTicket(ctx context.Context, deviceID string) (PreviewTicket, *fault.Error) {
	if s.live == nil {
		return PreviewTicket{}, fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "未配置实时预览服务")
	}
	trimmed := deviceID
	if trimmed == "" {
		trimmed = "mumu-la-pluma"
	}
	if len(trimmed) > 256 {
		return PreviewTicket{}, fault.Validation("/deviceId", "validation.invalid_argument", "deviceId 不能超过 256 字符")
	}
	request := PreviewTicketRequest{DeviceID: trimmed}
	if s.device != nil {
		adbPath, address, connErr := s.device.PreviewConnection(ctx, "")
		if connErr != nil {
			return PreviewTicket{}, connErr
		}
		request.ADBPath = adbPath
		request.Address = address
	}
	ticket, err := s.live.IssueTicket(ctx, request, previewTicketTTL)
	if err != nil {
		return PreviewTicket{}, err
	}
	if ticket.Websocket == "" {
		ticket.Websocket = "/webrtc-signaling/connect_client?token=" + ticket.Token
	}
	return ticket, nil
}

func pngDimensions(data []byte) (*int, *int) {
	if len(data) < 24 || string(data[12:16]) != "IHDR" {
		return nil, nil
	}
	width := int(data[16])<<24 | int(data[17])<<16 | int(data[18])<<8 | int(data[19])
	height := int(data[20])<<24 | int(data[21])<<16 | int(data[22])<<8 | int(data[23])
	if width <= 0 || height <= 0 {
		return nil, nil
	}
	return &width, &height
}
