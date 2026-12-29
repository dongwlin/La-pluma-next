package preview

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

func resolveAdvertisedIP(ctx context.Context, host string, allowHostname bool) (net.IP, error) {
	raw := strings.TrimSpace(host)
	if raw == "" {
		return nil, errors.New("host is empty")
	}
	if hostname, _, err := net.SplitHostPort(raw); err == nil {
		raw = hostname
	}
	raw = strings.Trim(raw, "[]")
	if ip := net.ParseIP(raw); ip != nil {
		if ipv4 := ip.To4(); ipv4 != nil {
			return ipv4, nil
		}
		return nil, errors.New("only IPv4 media candidates are supported")
	}
	if strings.EqualFold(raw, "localhost") {
		return net.IPv4(127, 0, 0, 1), nil
	}
	if !allowHostname {
		return nil, errors.New("host must be an IPv4 literal or match LA_PLUMA_PREVIEW_ADVERTISED_HOST")
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, raw)
	if err != nil || len(addresses) == 0 {
		return nil, errors.New("host cannot resolve to an IPv4 address")
	}
	for _, address := range addresses {
		if ipv4 := address.IP.To4(); ipv4 != nil {
			return ipv4, nil
		}
	}
	return nil, errors.New("host has no IPv4 address")
}

func (s *previewSession) startWebRTC(offerSDP string, ctx context.Context) (string, *fault.Error) {
	if strings.TrimSpace(offerSDP) == "" {
		return "", fault.Validation("/offer/sdp", "validation.invalid_argument", "WebRTC offer 不能为空")
	}
	setting := webrtc.SettingEngine{}
	setting.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	setting.SetICEUDPMux(s.gateway.udpMux)
	setting.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryOnly)
	setting.SetIncludeLoopbackCandidate(s.advertisedIP.IsLoopback())
	setting.SetNAT1To1IPs([]string{s.advertisedIP.String()}, webrtc.ICECandidateTypeHost)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(setting))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法创建 WebRTC 会话")
	}
	s.timerMu.Lock()
	s.pc = pc
	s.timerMu.Unlock()
	pc.OnDataChannel(s.attachInputChannel)
	pc.OnConnectionStateChange(s.handleConnectionState)
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offerSDP}); err != nil {
		if s.gateway.logger != nil {
			s.gateway.logger.Debug("preview offer rejected", "sessionId", s.id, "error", err.Error())
		}
		return "", fault.Validation("/offer", "validation.invalid_argument", "WebRTC offer 无法解析")
	}
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
	}, "video", "la-pluma-preview")
	if err != nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法创建视频轨道")
	}
	sender, err := pc.AddTrack(track)
	if err != nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法协商视频轨道")
	}
	s.timerMu.Lock()
	s.track = track
	s.sender = sender
	s.timerMu.Unlock()
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法生成 WebRTC 应答")
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法应用 WebRTC 应答")
	}
	gatherDone := webrtc.GatheringCompletePromise(pc)
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case <-gatherDone:
	case <-timer.C:
	case <-ctx.Done():
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "实时预览会话已取消")
	case <-s.ctx.Done():
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "实时预览会话已取消")
	}
	local := pc.LocalDescription()
	if local == nil {
		return "", fault.Unavailable("preview.webrtc_unavailable", "实时预览协商失败", "无法读取 WebRTC 应答")
	}
	return local.SDP, nil
}

func (s *previewSession) attachInputChannel(channel *webrtc.DataChannel) {
	if channel.Label() != "input-channel" {
		_ = channel.Close()
		return
	}
	s.timerMu.Lock()
	if s.closed.Load() {
		s.timerMu.Unlock()
		_ = channel.Close()
		return
	}
	s.inputChannel = channel
	s.timerMu.Unlock()
	channel.OnMessage(func(message webrtc.DataChannelMessage) {
		if message.IsString {
			s.handleInputMessage(message.Data)
		}
	})
}

func (s *previewSession) handleConnectionState(state webrtc.PeerConnectionState) {
	switch state {
	case webrtc.PeerConnectionStateConnected:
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
		first := !s.everConnected.Swap(true)
		wasConnected := s.connected.Swap(true)
		if first {
			s.streamReadyOnce.Do(func() { close(s.streamReady) })
		} else if !wasConnected {
			s.frames.resetForKeyframe()
			s.requestKeyframe()
		}
	case webrtc.PeerConnectionStateDisconnected:
		s.connected.Store(false)
		s.scheduleDisconnectClose()
	case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
		s.connected.Store(false)
		s.close()
	}
}
