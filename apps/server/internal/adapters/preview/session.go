package preview

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/pion/webrtc/v4"
)

const (
	scrcpyProcessKillGrace = 500 * time.Millisecond
	sessionAbandonTimeout  = 30 * time.Second
	disconnectCloseGrace   = 5 * time.Second
)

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

	pc              *webrtc.PeerConnection
	track           *webrtc.TrackLocalStaticSample
	inputChannel    *webrtc.DataChannel
	streamReady     chan struct{}
	streamReadyOnce sync.Once
	lastKeyframeAt  atomic.Int64

	timerMu         sync.Mutex
	abandonTimer    *time.Timer
	disconnectTimer *time.Timer
}

func newPreviewSession(gateway *Gateway, request usecase.PreviewSessionRequest, advertisedIP net.IP, setupCtx context.Context) (*previewSession, *fault.Error) {
	ctx, cancel := context.WithCancel(context.Background())
	session := &previewSession{
		gateway: gateway, deviceID: request.DeviceID, adbPath: request.ADBPath, address: request.Address,
		options: request.Options, advertisedIP: advertisedIP,
		ctx: ctx, cancel: cancel,
		frames: newVideoFrameQueue(), controls: newControlQueue(ctx.Done()),
		streamReady: make(chan struct{}),
	}
	if setupErr := session.setupScrcpy(setupCtx); setupErr != nil {
		session.close()
		return nil, setupErr
	}
	return session, nil
}

func (s *previewSession) start() {
	go s.readVideoLoop()
	go s.drainControlLoop()
	go s.writeControlLoop()
	go s.monitorProcess()
	go s.writeTrackLoop()
	s.timerMu.Lock()
	s.abandonTimer = time.AfterFunc(sessionAbandonTimeout, func() {
		if s.pc != nil && s.pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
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
	s.timerMu.Unlock()

	s.frames.close()
	if s.pc != nil {
		_ = s.pc.Close()
		s.pc = nil
	}
	if s.inputChannel != nil {
		_ = s.inputChannel.Close()
		s.inputChannel = nil
	}
	if s.controlConn != nil {
		_ = s.controlConn.Close()
		s.controlConn = nil
	}
	if s.videoConn != nil {
		_ = s.videoConn.Close()
		s.videoConn = nil
	}
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}
	if s.process != nil {
		s.process.stop()
		s.process = nil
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

func (s *previewSession) setVideoConfig(config []byte) {
	if len(config) == 0 || len(config) > maxVideoConfigSize {
		return
	}
	copied := append([]byte(nil), config...)
	s.configMu.Lock()
	s.config = copied
	s.configMu.Unlock()
}

func (s *previewSession) withVideoConfig(frame []byte) []byte {
	s.configMu.Lock()
	config := s.config
	if len(config) > 0 && len(config)+len(frame) <= maxVideoPacketSize {
		combined := make([]byte, 0, len(config)+len(frame))
		combined = append(combined, config...)
		combined = append(combined, frame...)
		s.configMu.Unlock()
		return combined
	}
	s.configMu.Unlock()
	return frame
}

func (s *previewSession) requestKeyframe() {
	now := time.Now().UnixNano()
	last := s.lastKeyframeAt.Load()
	if last != 0 && now-last < int64(500*time.Millisecond) {
		return
	}
	if !s.lastKeyframeAt.CompareAndSwap(last, now) {
		return
	}
	s.controls.enqueue([]byte{controlMessageResetVideo}, true)
}

func (s *previewSession) scheduleDisconnectClose() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	if s.disconnectTimer != nil {
		s.disconnectTimer.Stop()
	}
	s.disconnectTimer = time.AfterFunc(disconnectCloseGrace, func() {
		if s.pc != nil && s.pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
			s.close()
		}
	})
}

func (s *previewSession) monitorProcess() {
	process := s.process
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

func (s *previewSession) writeControlLoop() {
	conn := s.controlConn
	for {
		select {
		case <-s.ctx.Done():
			return
		case message := <-s.controls.queue:
			if conn == nil {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if _, err := conn.Write(message); err != nil {
				if s.gateway.logger != nil && s.ctx.Err() == nil {
					s.gateway.logger.Debug("preview control write failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
				return
			}
		}
	}
}

func (s *previewSession) drainControlLoop() {
	conn := s.controlConn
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
