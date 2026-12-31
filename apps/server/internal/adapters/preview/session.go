package preview

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

const (
	scrcpyProcessKillGrace     = 500 * time.Millisecond
	sessionAbandonTimeout      = 30 * time.Second
	disconnectCloseGrace       = 5 * time.Second
	keyframeRequestMinInterval = 250 * time.Millisecond
	sessionFailureCloseGrace   = 500 * time.Millisecond
	controlWriteTimeoutBase    = 2 * time.Second
	controlWriteTimeoutMax     = 10 * time.Second
	controlWriteChunkBytes     = 32 << 10
	controlWriteChunkDuration  = time.Second
	clipboardPasteInjectGrace  = 200 * time.Millisecond
)

type videoSizeLimits struct {
	packetBytes int
	frameBytes  int
	queueBytes  int
}

func deriveVideoSizeLimits(options usecase.PreviewScrcpyOptions) videoSizeLimits {
	bitrateBurst := int64(options.Bitrate/8) * 2
	uncompressedFrame := int64(options.MaxSize) * int64(options.MaxSize) * 3 / 2
	packetBytes := max(int64(minVideoPacketBytes), bitrateBurst, uncompressedFrame)
	if packetBytes > int64(maxVideoPacketLimit) {
		packetBytes = int64(maxVideoPacketLimit)
	}
	frameBytes := int(packetBytes) + maxVideoConfigSize
	return videoSizeLimits{packetBytes: int(packetBytes), frameBytes: frameBytes, queueBytes: frameBytes * 2}
}

type previewSession struct {
	gateway      *Gateway
	id           string
	deviceID     string
	adbPath      string
	address      string
	options      usecase.PreviewScrcpyOptions
	advertisedIP net.IP

	ctx    context.Context
	cancel context.CancelFunc
	closed atomic.Bool

	scid        uint32
	socketName  string
	tunnelKind  string
	tunnelPort  int
	listener    net.Listener
	process     *scrcpyProcess
	videoConn   net.Conn
	controlConn net.Conn

	width    atomic.Int32
	height   atomic.Int32
	configMu sync.Mutex
	config   []byte

	frames   *videoFrameQueue
	controls *controlQueue

	videoLimits videoSizeLimits

	pc                *webrtc.PeerConnection
	track             *videoTrack
	sender            *webrtc.RTPSender
	inputChannel      *webrtc.DataChannel
	streamReady       chan struct{}
	streamReadyOnce   sync.Once
	connected         atomic.Bool
	everConnected     atomic.Bool
	lastKeyframeAt    atomic.Int64
	clipboardSequence atomic.Uint64

	timerMu         sync.Mutex
	abandonTimer    *time.Timer
	disconnectTimer *time.Timer
}

func newPreviewSession(gateway *Gateway, request usecase.PreviewSessionRequest, advertisedIP net.IP, setupCtx context.Context) (*previewSession, *fault.Error) {
	limits := deriveVideoSizeLimits(request.Options)
	ctx, cancel := context.WithCancel(context.Background())
	session := &previewSession{
		gateway: gateway, deviceID: request.DeviceID, adbPath: request.ADBPath, address: request.Address,
		options: request.Options, advertisedIP: advertisedIP,
		ctx: ctx, cancel: cancel,
		frames: newVideoFrameQueue(limits.queueBytes), controls: newControlQueue(ctx.Done()),
		videoLimits: limits,
		streamReady: make(chan struct{}),
	}
	if setupErr := session.setupScrcpy(setupCtx); setupErr != nil {
		session.close()
		return nil, setupErr
	}
	return session, nil
}

func (s *previewSession) start() {
	s.timerMu.Lock()
	if s.closed.Load() {
		s.timerMu.Unlock()
		return
	}
	videoConn := s.videoConn
	controlConn := s.controlConn
	process := s.process
	track := s.track
	sender := s.sender
	pc := s.pc
	s.timerMu.Unlock()
	go func() {
		if err := s.readVideoLoop(videoConn); err != nil {
			s.failSession(err)
		}
	}()
	go s.drainControlLoop(controlConn)
	go s.writeControlLoop(controlConn)
	go s.monitorProcess(process)
	go s.writeTrackLoop(track)
	go s.readRTCPLoop(sender)
	s.requestKeyframe()
	s.timerMu.Lock()
	if s.closed.Load() {
		s.timerMu.Unlock()
		return
	}
	s.abandonTimer = time.AfterFunc(sessionAbandonTimeout, func() {
		if s.closed.Load() {
			return
		}
		if pc != nil && pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
			if s.gateway.logger != nil {
				s.gateway.logger.Info("preview session abandoned before connect", "sessionId", s.id)
			}
			s.close()
		}
	})
	s.timerMu.Unlock()
}

func (s *previewSession) close() {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}
	s.cancel()
	s.timerMu.Lock()
	if s.abandonTimer != nil {
		s.abandonTimer.Stop()
		s.abandonTimer = nil
	}
	if s.disconnectTimer != nil {
		s.disconnectTimer.Stop()
		s.disconnectTimer = nil
	}
	pc := s.pc
	s.pc = nil
	channel := s.inputChannel
	s.inputChannel = nil
	process := s.process
	s.process = nil
	s.track = nil
	s.sender = nil
	controlConn := s.controlConn
	s.controlConn = nil
	videoConn := s.videoConn
	s.videoConn = nil
	listener := s.listener
	s.listener = nil
	s.timerMu.Unlock()

	s.frames.close()
	if pc != nil {
		_ = pc.Close()
	}
	if channel != nil {
		_ = channel.Close()
	}
	if controlConn != nil {
		_ = controlConn.Close()
	}
	if videoConn != nil {
		_ = videoConn.Close()
	}
	if listener != nil {
		_ = listener.Close()
	}
	if process != nil {
		process.stop()
	}
	s.removeTunnel()
	s.gateway.removeSession(s)
	if s.gateway.logger != nil {
		s.gateway.logger.Debug("preview session cleaned up", "sessionId", s.id, "deviceId", s.deviceID)
	}
}

func (s *previewSession) removeTunnel() {
	if s.adbPath == "" || s.address == "" || s.tunnelKind == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	switch s.tunnelKind {
	case "reverse":
		_, _ = runADB(ctx, s.adbPath, s.address, "reverse", "--remove", "localabstract:"+s.socketName)
	case "forward":
		_, _ = runADB(ctx, s.adbPath, s.address, "forward", "--remove", "tcp:"+strconv.Itoa(s.tunnelPort))
	}
	s.tunnelKind = ""
}

func (s *previewSession) videoSize() (uint16, uint16) {
	width := s.width.Load()
	height := s.height.Load()
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if width > 0xffff {
		width = 0xffff
	}
	if height > 0xffff {
		height = 0xffff
	}
	return uint16(width), uint16(height)
}

func (s *previewSession) setVideoSize(width, height uint32) {
	if width == 0 || height == 0 || width > 0xffff || height > 0xffff {
		return
	}
	s.width.Store(int32(width))
	s.height.Store(int32(height))
}

func (s *previewSession) setVideoConfig(config []byte) error {
	if len(config) == 0 {
		return nil
	}
	if len(config) > maxVideoConfigSize {
		return fmt.Errorf("preview video config packet exceeds limit: size=%d limit=%d", len(config), maxVideoConfigSize)
	}
	copied := append([]byte(nil), config...)
	s.configMu.Lock()
	s.config = copied
	s.configMu.Unlock()
	return nil
}

func (s *previewSession) withVideoConfig(frame []byte) ([]byte, error) {
	s.configMu.Lock()
	config := s.config
	if len(config) == 0 {
		s.configMu.Unlock()
		return frame, nil
	}
	if len(config)+len(frame) > s.videoLimits.frameBytes {
		s.configMu.Unlock()
		return nil, fmt.Errorf("preview keyframe with config exceeds limit: frame=%d config=%d limit=%d", len(frame), len(config), s.videoLimits.frameBytes)
	}
	combined := make([]byte, 0, len(config)+len(frame))
	combined = append(combined, config...)
	combined = append(combined, frame...)
	s.configMu.Unlock()
	return combined, nil
}

func (s *previewSession) failSession(cause error) {
	if s.closed.Load() {
		return
	}
	if s.gateway.logger != nil {
		s.gateway.logger.Warn("preview video stream failed",
			"sessionId", s.id, "deviceId", s.deviceID, "error", cause.Error())
	}
	if s.notifyClientError("实时预览视频流异常，请降低画质或码率后重试") {
		time.AfterFunc(sessionFailureCloseGrace, s.close)
		return
	}
	s.close()
}

func (s *previewSession) notifyClientError(message string) bool {
	s.timerMu.Lock()
	channel := s.inputChannel
	s.timerMu.Unlock()
	if channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return false
	}
	payload, err := json.Marshal(struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}{Type: "error", Message: message})
	if err != nil {
		return false
	}
	return channel.SendText(string(payload)) == nil
}

func (s *previewSession) requestKeyframe() {
	now := time.Now().UnixNano()
	last := s.lastKeyframeAt.Load()
	if last != 0 && now-last < int64(keyframeRequestMinInterval) {
		return
	}
	if !s.lastKeyframeAt.CompareAndSwap(last, now) {
		return
	}
	if !s.controls.enqueue([]byte{controlMessageResetVideo}, false) {
		s.lastKeyframeAt.CompareAndSwap(now, last)
	}
}

func (s *previewSession) readRTCPLoop(sender *webrtc.RTPSender) {
	if sender == nil {
		return
	}
	for {
		packets, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, packet := range packets {
			switch packet.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				s.frames.resetForKeyframe()
				s.requestKeyframe()
			}
		}
	}
}

func (s *previewSession) scheduleDisconnectClose() {
	s.timerMu.Lock()
	if s.disconnectTimer != nil {
		s.disconnectTimer.Stop()
	}
	pc := s.pc
	s.disconnectTimer = time.AfterFunc(disconnectCloseGrace, func() {
		if s.closed.Load() {
			return
		}
		if pc != nil && pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
			s.close()
		}
	})
	s.timerMu.Unlock()
}

func (s *previewSession) monitorProcess(process *scrcpyProcess) {
	if process == nil {
		return
	}
	<-process.done
	if s.closed.Load() {
		return
	}
	if s.gateway.logger != nil {
		s.gateway.logger.Warn("preview scrcpy-server exited unexpectedly",
			"sessionId", s.id, "deviceId", s.deviceID, "output", process.message())
	}
	s.close()
}

func controlWriteTimeout(messageSize int) time.Duration {
	if messageSize <= controlWriteChunkBytes {
		return controlWriteTimeoutBase
	}
	timeout := controlWriteTimeoutBase + time.Duration(messageSize/controlWriteChunkBytes)*controlWriteChunkDuration
	if timeout > controlWriteTimeoutMax {
		return controlWriteTimeoutMax
	}
	return timeout
}

func (s *previewSession) pauseAfterClipboardPaste() bool {
	timer := time.NewTimer(clipboardPasteInjectGrace)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *previewSession) writeControlLoop(conn net.Conn) {
	if conn == nil {
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case message := <-s.controls.queue:
			_ = conn.SetWriteDeadline(time.Now().Add(controlWriteTimeout(len(message))))
			if _, err := conn.Write(message); err != nil {
				if s.gateway.logger != nil && s.ctx.Err() == nil {
					s.gateway.logger.Debug("preview control write failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
				return
			}
			if len(message) > 9 && message[0] == controlMessageSetClipboard && message[9] != 0 {
				if !s.pauseAfterClipboardPaste() {
					return
				}
			}
		}
	}
}

func (s *previewSession) drainControlLoop(conn net.Conn) {
	if conn == nil {
		return
	}
	buffer := make([]byte, 1024)
	for {
		if _, err := conn.Read(buffer); err != nil {
			if !s.closed.Load() {
				s.close()
			}
			return
		}
	}
}
