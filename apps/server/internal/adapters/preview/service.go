package preview

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/pion/ice/v4"
)

const (
	defaultPreviewUDPPort = 50000
	maxPreviewSessions    = 8
	sessionSetupTimeout   = 25 * time.Second
)

type Options struct {
	UDPPort        int
	AdvertisedHost string
	Logger         *slog.Logger
}

type Gateway struct {
	logger         *slog.Logger
	udpPort        int
	advertisedHost string
	udpMux         ice.UDPMux
	udpErr         error
	mu             sync.Mutex
	sessions       map[string]*previewSession
	pending        int
	closed         bool
	closeOne       sync.Once
}

func New(opts Options) *Gateway {
	port := opts.UDPPort
	if port <= 0 {
		port = defaultPreviewUDPPort
	}
	gateway := &Gateway{
		logger: opts.Logger, udpPort: port, advertisedHost: strings.TrimSpace(opts.AdvertisedHost),
		sessions: map[string]*previewSession{},
	}
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
	var mux ice.UDPMux
	if err == nil {
		_ = udpConn.SetReadBuffer(4 << 20)
		_ = udpConn.SetWriteBuffer(4 << 20)
		mux = ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: udpConn})
	}
	if err != nil {
		gateway.udpErr = err
		if gateway.logger != nil {
			gateway.logger.Warn("preview media UDP port unavailable", "udpPort", port, "error", err.Error())
		}
	} else {
		gateway.udpMux = mux
	}
	if gateway.logger != nil {
		gateway.logger.Debug("preview scrcpy assets embedded",
			"version", scrcpyVersion,
			"binaryBytes", len(scrcpyServerBinary),
			"licenseBytes", len(scrcpyServerLicense))
	}
	return gateway
}

func (g *Gateway) Status(_ context.Context) usecase.PreviewLiveState {
	g.mu.Lock()
	defer g.mu.Unlock()
	state := usecase.PreviewLiveState{
		ServerRunning: !g.closed,
		Devices:       []string{},
		Viewers:       len(g.sessions),
		UDPPort:       g.udpPort,
	}
	counts := map[string]int{}
	for _, session := range g.sessions {
		if session.deviceID != "" {
			counts[session.deviceID]++
		}
	}
	for device := range counts {
		state.Devices = append(state.Devices, device)
	}
	sort.Strings(state.Devices)
	if len(counts) > 0 {
		state.DeviceViewers = counts
	}
	if g.udpErr != nil {
		state.Note = fmt.Sprintf("实时预览媒体端口 %d 不可用，请检查端口占用或配置 LA_PLUMA_PREVIEW_UDP_PORT", g.udpPort)
	} else if g.closed {
		state.Note = "服务正在关闭"
	}
	return state
}

func (g *Gateway) OpenSession(ctx context.Context, request usecase.PreviewSessionRequest) (usecase.PreviewSessionAnswer, *fault.Error) {
	if g.udpErr != nil || g.udpMux == nil {
		return usecase.PreviewSessionAnswer{}, fault.Unavailable(
			"preview.media_unavailable", "实时预览媒体端口不可用",
			fmt.Sprintf("实时预览媒体端口 %d 不可用，请检查端口占用或配置 LA_PLUMA_PREVIEW_UDP_PORT", g.udpPort),
		)
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return usecase.PreviewSessionAnswer{}, fault.Unavailable("preview.media_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	if len(g.sessions)+g.pending >= maxPreviewSessions {
		g.mu.Unlock()
		return usecase.PreviewSessionAnswer{}, fault.Unavailable("preview.session_limit", "实时预览会话已达上限", "并发实时预览会话数已达上限，请先断开关闭其他预览")
	}
	g.pending++
	g.mu.Unlock()
	reserved := true
	defer func() {
		if reserved {
			g.mu.Lock()
			g.pending--
			g.mu.Unlock()
		}
	}()

	setupCtx, cancelSetup := context.WithTimeout(ctx, sessionSetupTimeout)
	defer cancelSetup()
	advertisedHost := request.AdvertisedHost
	allowHostname := false
	if g.advertisedHost != "" {
		advertisedHost = g.advertisedHost
		allowHostname = true
	}
	advertisedIP, err := resolveAdvertisedIP(setupCtx, advertisedHost, allowHostname)
	if err != nil {
		if g.logger != nil {
			g.logger.Warn("preview advertised host cannot resolve IPv4", "error", err.Error())
		}
		return usecase.PreviewSessionAnswer{}, fault.Unavailable(
			"preview.media_address_unavailable", "实时预览地址不可用",
			"无法从当前访问地址解析 IPv4 媒体地址，请通过 IPv4 地址访问或设置 LA_PLUMA_PREVIEW_ADVERTISED_HOST",
		)
	}
	session, setupErr := newPreviewSession(g, request, advertisedIP, setupCtx)
	if setupErr != nil {
		return usecase.PreviewSessionAnswer{}, setupErr
	}
	sessionID := id.NewV4()
	session.id = sessionID
	answer, answerErr := session.startWebRTC(request.OfferSDP, setupCtx)
	if answerErr != nil {
		session.close()
		return usecase.PreviewSessionAnswer{}, answerErr
	}

	session.start()
	g.mu.Lock()
	g.pending--
	reserved = false
	if g.closed {
		g.mu.Unlock()
		session.close()
		return usecase.PreviewSessionAnswer{}, fault.Unavailable("preview.media_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	if len(g.sessions) >= maxPreviewSessions {
		g.mu.Unlock()
		session.close()
		return usecase.PreviewSessionAnswer{}, fault.Unavailable("preview.session_limit", "实时预览会话已达上限", "并发实时预览会话数已达上限，请先断开关闭其他预览")
	}
	g.sessions[sessionID] = session
	g.mu.Unlock()

	if g.logger != nil {
		g.logger.Info("preview session opened", "sessionId", sessionID, "deviceId", session.deviceID, "address", session.address)
	}
	return usecase.PreviewSessionAnswer{
		SessionID: sessionID,
		Answer:    usecase.PreviewSessionDescription{Type: "answer", SDP: answer},
	}, nil
}

func (g *Gateway) CloseSession(sessionID string) {
	g.mu.Lock()
	session := g.sessions[sessionID]
	delete(g.sessions, sessionID)
	g.mu.Unlock()
	if session != nil {
		session.close()
		if g.logger != nil {
			g.logger.Info("preview session closed", "sessionId", sessionID)
		}
	}
}

func (g *Gateway) removeSession(session *previewSession) {
	if session == nil || session.id == "" {
		return
	}
	g.mu.Lock()
	if current, exists := g.sessions[session.id]; exists && current == session {
		delete(g.sessions, session.id)
	}
	g.mu.Unlock()
}

func (g *Gateway) Close() {
	g.closeOne.Do(func() {
		g.mu.Lock()
		g.closed = true
		sessions := make([]*previewSession, 0, len(g.sessions))
		for _, session := range g.sessions {
			sessions = append(sessions, session)
		}
		g.sessions = map[string]*previewSession{}
		mux := g.udpMux
		g.udpMux = nil
		g.mu.Unlock()

		var wg sync.WaitGroup
		for _, session := range sessions {
			wg.Add(1)
			go func(item *previewSession) {
				defer wg.Done()
				item.close()
			}(session)
		}
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
		}
		if mux != nil {
			_ = mux.Close()
		}
	})
}
