package usecase

import (
	"context"
	"log/slog"
	"strings"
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

type previewCapture struct {
	done chan struct{}
	data []byte
	err  *fault.Error
}

type previewActiveProfileProvider interface {
	ActiveProfileID(ctx context.Context) (string, *fault.Error)
}

type PreviewService struct {
	store  SettingsRepository
	live   PreviewLivePort
	device PreviewDevicePort
	clock  clock.Clock
	logger *slog.Logger

	mu          sync.Mutex
	snapshots   map[string]*previewSnapshotCache
	lastAttempt map[string]time.Time
	captures    map[string]*previewCapture
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	started     bool
}

const previewTicketTTL = 15 * time.Second

func NewPreviewService(store SettingsRepository, live PreviewLivePort, c clock.Clock, logger *slog.Logger) *PreviewService {
	return &PreviewService{
		store: store, live: live, clock: c, logger: logger,
		snapshots: map[string]*previewSnapshotCache{}, lastAttempt: map[string]time.Time{},
		captures: map[string]*previewCapture{},
	}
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

func previewProfileKey(profileID string) string {
	return strings.ToLower(strings.TrimSpace(profileID))
}

func (s *PreviewService) resolveProfileKey(ctx context.Context, profileID string) (string, *fault.Error) {
	key := previewProfileKey(profileID)
	if key != "" {
		return key, nil
	}
	if s.device == nil {
		return "", nil
	}
	provider, ok := s.device.(previewActiveProfileProvider)
	if !ok {
		return "", nil
	}
	active, err := provider.ActiveProfileID(ctx)
	if err != nil {
		return "", err
	}
	return previewProfileKey(active), nil
}

func (s *PreviewService) snapshotEntryLocked(key string) *previewSnapshotCache {
	entry := s.snapshots[key]
	if entry == nil {
		entry = &previewSnapshotCache{}
		s.snapshots[key] = entry
	}
	return entry
}

func (s *PreviewService) snapshotTick(ctx context.Context) {
	if s.device == nil || !s.device.Reconciled() {
		return
	}
	profileID, profileErr := s.resolveProfileKey(ctx, "")
	if profileErr != nil || profileID == "" {
		return
	}
	config := s.config(ctx)
	interval := time.Duration(config.SnapshotIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 10 * time.Second
	}
	now := s.clock.Now()
	s.mu.Lock()
	last := s.lastAttempt[profileID]
	if !last.IsZero() && now.Sub(last) < interval {
		s.mu.Unlock()
		return
	}
	s.lastAttempt[profileID] = now
	s.mu.Unlock()
	data, captureErr := s.device.Screenshot(ctx, profileID)
	if captureErr != nil {
		s.mu.Lock()
		entry := s.snapshotEntryLocked(profileID)
		entry.errCode = captureErr.Code
		entry.errMessage = captureErr.Title
		s.mu.Unlock()
		return
	}
	width, height := pngDimensions(data)
	capturedAt := clock.NowMillis(s.clock)
	s.mu.Lock()
	s.snapshots[profileID] = &previewSnapshotCache{
		data: append([]byte(nil), data...), capturedAt: capturedAt, width: width, height: height,
	}
	s.mu.Unlock()
}

func waitPreviewCapture(ctx context.Context, call *previewCapture) ([]byte, *fault.Error) {
	select {
	case <-call.done:
		if call.err != nil {
			return nil, call.err
		}
		return append([]byte(nil), call.data...), nil
	case <-ctx.Done():
		return nil, fault.Unavailable("preview.snapshot_unavailable", "快照尚未就绪", "快照抓取已取消")
	}
}

func (s *PreviewService) completePreviewCapture(key string, call *previewCapture, data []byte, captureErr *fault.Error) {
	s.mu.Lock()
	if s.captures[key] == call {
		delete(s.captures, key)
	}
	if captureErr != nil {
		entry := s.snapshotEntryLocked(key)
		entry.errCode = captureErr.Code
		entry.errMessage = captureErr.Title
	} else {
		width, height := pngDimensions(data)
		s.snapshots[key] = &previewSnapshotCache{
			data: append([]byte(nil), data...), capturedAt: clock.NowMillis(s.clock), width: width, height: height,
		}
		call.data = append([]byte(nil), data...)
	}
	call.err = captureErr
	s.lastAttempt[key] = s.clock.Now()
	close(call.done)
	s.mu.Unlock()
}

func (s *PreviewService) SnapshotFrame(ctx context.Context, profileID string) ([]byte, *fault.Error) {
	key, keyErr := s.resolveProfileKey(ctx, profileID)
	if keyErr != nil {
		return nil, fault.Unavailable("preview.snapshot_unavailable", "快照尚未就绪", "无法解析当前执行配置")
	}
	if key == "" {
		return nil, fault.Unavailable("preview.snapshot_unavailable", "快照尚未就绪", "设备对账后服务端将按间隔生成快照")
	}
	s.mu.Lock()
	if entry := s.snapshots[key]; entry != nil && len(entry.data) > 0 {
		data := append([]byte(nil), entry.data...)
		s.mu.Unlock()
		return data, nil
	}
	if call, ok := s.captures[key]; ok {
		s.mu.Unlock()
		return waitPreviewCapture(ctx, call)
	}
	call := &previewCapture{done: make(chan struct{})}
	s.captures[key] = call
	s.lastAttempt[key] = s.clock.Now()
	s.mu.Unlock()
	if s.device == nil || !s.device.Reconciled() {
		captureErr := fault.Unavailable("preview.snapshot_unavailable", "快照尚未就绪", "设备对账后服务端将按间隔生成快照")
		s.completePreviewCapture(key, call, nil, captureErr)
		return waitPreviewCapture(ctx, call)
	}
	data, captureErr := s.device.Screenshot(ctx, key)
	s.completePreviewCapture(key, call, data, captureErr)
	if captureErr != nil {
		return nil, captureErr
	}
	return append([]byte(nil), data...), nil
}

func (s *PreviewService) Status(ctx context.Context, profileIDs ...string) PreviewState {
	requestedProfile := ""
	if len(profileIDs) > 0 {
		requestedProfile = profileIDs[0]
	}
	key, keyErr := s.resolveProfileKey(ctx, requestedProfile)
	if keyErr != nil {
		key = ""
	}
	config := s.config(ctx)
	now := clock.NowMillis(s.clock)
	intervalMs := int64(config.SnapshotIntervalSeconds) * 1000
	s.mu.Lock()
	var cache previewSnapshotCache
	if entry := s.snapshots[key]; entry != nil {
		cache = *entry
		cache.data = append([]byte(nil), entry.data...)
	}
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
