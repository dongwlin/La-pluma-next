package preview

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const (
	defaultPreviewPort = 8443
	maxTicketCount     = 256
	ticketCapacity     = 256
	previewViewerLimit = 2048
)

type Options struct {
	Dir      string
	Port     int
	Username string
	Password string
	HostIP   string
}

type ticketEntry struct {
	upstreamToken string
	deviceID      string
	expiresAt     time.Time
}

type managedServer struct {
	cmd     *exec.Cmd
	logFile *os.File
	done    chan struct{}
}

type Gateway struct {
	dir      string
	port     int
	username string
	password string
	hostIP   string
	baseURL  string
	proxy    *httputil.ReverseProxy

	lifecycleMu sync.Mutex
	agentMu     sync.Mutex
	mu          sync.Mutex
	tickets     map[string]ticketEntry
	ticketKeys  []string
	viewers     map[string]int
	viewerIDs   map[int]string
	nextViewer  int
	active      map[net.Conn]struct{}
	managed     *managedServer
	agentOwners map[string]*deviceAgentOwner
	closed      bool
}

func New(opts Options) *Gateway {
	port := opts.Port
	if port <= 0 {
		port = defaultPreviewPort
	}
	username := strings.TrimSpace(opts.Username)
	password := opts.Password
	gateway := &Gateway{
		dir: strings.TrimSpace(opts.Dir), port: port,
		username: username, password: password, hostIP: strings.TrimSpace(opts.HostIP),
		baseURL: "http://127.0.0.1:" + strconv.Itoa(port),
		tickets: map[string]ticketEntry{}, viewers: map[string]int{},
		viewerIDs: map[int]string{}, nextViewer: 1, active: map[net.Conn]struct{}{},
		agentOwners: map[string]*deviceAgentOwner{},
	}
	target, _ := url.Parse(gateway.baseURL)
	transport := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2: false,
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(request *http.Request) {
		originalDirector(request)
		request.URL.Scheme = target.Scheme
		request.URL.Host = target.Host
		request.Host = target.Host
		request.Header.Del("Origin")
		request.Header.Del("Proxy-Authorization")
	}
	proxy.Transport = transport
	proxy.ErrorHandler = func(writer http.ResponseWriter, _ *http.Request, err error) {
		status := http.StatusBadGateway
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			status = http.StatusGatewayTimeout
		}
		writer.WriteHeader(status)
	}
	gateway.proxy = proxy
	return gateway
}

func (g *Gateway) isClosed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closed
}

func (g *Gateway) weakCredentials() bool {
	return g.username == "" || g.password == "admin123"
}

func (g *Gateway) probe(ctx context.Context) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	requestCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, g.baseURL+"/", nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, _ = io.CopyN(io.Discard, response.Body, 4096)
	return response.StatusCode >= 200 && response.StatusCode < 400
}

func (g *Gateway) upstreamLogin(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]string{"username": g.username, "password": g.password})
	requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, g.baseURL+"/api/login", strings.NewReader(string(body)))
	if err != nil {
		return "", errors.New("login request failed")
	}
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("signaling login failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", errors.New("signaling login rejected")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		return "", errors.New("signaling login response unreadable")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || strings.TrimSpace(payload.Token) == "" {
		return "", errors.New("signaling login token missing")
	}
	return payload.Token, nil
}

func (g *Gateway) upstreamDeviceList(ctx context.Context, token string) ([]any, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, g.baseURL+"/devices", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, errors.New("devices request rejected")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 256*1024))
	if err != nil {
		return nil, err
	}
	var list []any
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (g *Gateway) upstreamDevices(ctx context.Context, token string) []string {
	list, err := g.upstreamDeviceList(ctx, token)
	if err != nil {
		return []string{}
	}
	devices := make([]string, 0, len(list))
	for _, item := range list {
		switch typed := item.(type) {
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				devices = append(devices, trimmed)
			}
		case map[string]any:
			for _, key := range []string{"device_id", "id"} {
				if text, ok := typed[key].(string); ok && strings.TrimSpace(text) != "" {
					devices = append(devices, strings.TrimSpace(text))
					break
				}
			}
		}
	}
	return devices
}

func (g *Gateway) Status(ctx context.Context) usecase.PreviewLiveState {
	weak := g.weakCredentials()
	reachable := g.probe(ctx)
	devices := []string{}
	if reachable {
		if token, err := g.upstreamLogin(ctx); err == nil {
			devices = g.upstreamDevices(ctx, token)
		}
	}
	g.mu.Lock()
	managedRunning := g.managed != nil
	viewers := len(g.viewerIDs)
	deviceViewers := map[string]int{}
	for device, count := range g.viewers {
		if count > 0 {
			deviceViewers[device] = count
		}
	}
	g.mu.Unlock()
	state := usecase.PreviewLiveState{
		Reachable: reachable, ServerRunning: reachable || managedRunning,
		Managed: managedRunning, WeakCredentials: weak, Devices: devices,
		Viewers: viewers, DeviceViewers: deviceViewers, Port: g.port,
		SignalingUrl: "/webrtc-signaling",
	}
	switch {
	case weak:
		state.Note = "默认 admin/admin123 仍在生效；建议修改 LA_PLUMA_WEBRTC_PASSWORD 并与上游保持一致"
	case !reachable && !managedRunning:
		state.Note = "实时预览信令服务未运行；快照模式始终可用，可预装 ScrcpyOverWebRTC 组件或在外部启动信令服务"
	}
	return state
}

func (g *Gateway) IssueTicket(ctx context.Context, request usecase.PreviewTicketRequest, ttl time.Duration) (usecase.PreviewTicket, *fault.Error) {
	deviceID := request.DeviceID
	if err := g.ensureUpstream(ctx); err != nil {
		return usecase.PreviewTicket{}, err
	}
	upstreamToken, err := g.upstreamLogin(ctx)
	if err != nil {
		return usecase.PreviewTicket{}, fault.New(503, "preview.signaling_unavailable", "实时预览服务不可用", "WebRTC 信令登录失败；请核对本服务与上游的账号密码一致")
	}
	if err := g.ensureDeviceAgent(ctx, upstreamToken, deviceID, request.ADBPath, request.Address); err != nil {
		return usecase.PreviewTicket{}, err
	}
	now := time.Now()
	g.mu.Lock()
	for ticket, entry := range g.tickets {
		if !entry.expiresAt.After(now) {
			delete(g.tickets, ticket)
		}
	}
	for len(g.tickets) >= maxTicketCount && len(g.ticketKeys) > 0 {
		oldest := g.ticketKeys[0]
		g.ticketKeys = g.ticketKeys[1:]
		delete(g.tickets, oldest)
	}
	ticket := id.NewV4()
	g.tickets[ticket] = ticketEntry{upstreamToken: upstreamToken, deviceID: deviceID, expiresAt: now.Add(ttl)}
	g.ticketKeys = append(g.ticketKeys, ticket)
	g.mu.Unlock()
	return usecase.PreviewTicket{
		Token: ticket, ExpiresInMs: int(ttl / time.Millisecond),
		Websocket: "/webrtc-signaling/connect_client?token=" + ticket, DeviceID: deviceID,
	}, nil
}

func (g *Gateway) consumeTicket(ticket, deviceID string) (ticketEntry, bool) {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, exists := g.tickets[ticket]
	delete(g.tickets, ticket)
	if !exists || !entry.expiresAt.After(now) {
		return ticketEntry{}, false
	}
	if entry.deviceID != "" && deviceID != "" && entry.deviceID != deviceID {
		return ticketEntry{}, false
	}
	if deviceID == "" {
		deviceID = entry.deviceID
	}
	entry.deviceID = deviceID
	return entry, true
}

func (g *Gateway) addViewer(deviceID string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.nextViewer <= 0 {
		g.nextViewer = 1
	}
	viewerID := g.nextViewer
	g.nextViewer++
	if len(g.viewerIDs) >= previewViewerLimit {
		return viewerID
	}
	g.viewerIDs[viewerID] = deviceID
	if deviceID != "" {
		g.viewers[deviceID]++
	}
	return viewerID
}

func (g *Gateway) removeViewer(viewerID int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	deviceID, exists := g.viewerIDs[viewerID]
	if !exists {
		return
	}
	delete(g.viewerIDs, viewerID)
	if deviceID != "" {
		g.viewers[deviceID]--
		if g.viewers[deviceID] <= 0 {
			delete(g.viewers, deviceID)
		}
	}
}

func (g *Gateway) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/webrtc-signaling/connect_client" {
		http.NotFound(writer, request)
		return
	}
	ticket := strings.TrimSpace(request.URL.Query().Get("token"))
	deviceID := strings.TrimSpace(request.URL.Query().Get("deviceId"))
	if ticket == "" || len(deviceID) > 256 {
		http.Error(writer, "Not Found", http.StatusNotFound)
		return
	}
	entry, ok := g.consumeTicket(ticket, deviceID)
	if !ok {
		http.Error(writer, "Unauthorized", http.StatusUnauthorized)
		return
	}
	viewerID := g.addViewer(entry.deviceID)
	tracking := &hijackTrackingWriter{ResponseWriter: writer, gateway: g, viewerID: viewerID}
	defer func() {
		if !tracking.hijacked {
			g.removeViewer(viewerID)
		}
	}()
	target := request.Clone(request.Context())
	target.URL.Path = "/connect_client"
	query := url.Values{}
	query.Set("token", entry.upstreamToken)
	target.URL.RawQuery = query.Encode()
	target.RequestURI = target.URL.RequestURI()
	whitelist := map[string]struct{}{
		"Connection": {}, "Upgrade": {}, "Sec-Websocket-Key": {}, "Sec-Websocket-Version": {},
		"Sec-Websocket-Protocol": {}, "Sec-Websocket-Extensions": {}, "User-Agent": {},
	}
	headers := http.Header{}
	for key, values := range request.Header {
		if _, allowed := whitelist[http.CanonicalHeaderKey(key)]; !allowed {
			continue
		}
		for _, value := range values {
			headers.Add(key, value)
		}
	}
	target.Header = headers
	g.proxy.ServeHTTP(tracking, target)
}

type trackedConn struct {
	net.Conn
	gateway  *Gateway
	viewerID int
	once     sync.Once
}

func (c *trackedConn) Close() error {
	c.once.Do(func() {
		c.gateway.removeViewer(c.viewerID)
		c.gateway.mu.Lock()
		delete(c.gateway.active, c)
		c.gateway.mu.Unlock()
	})
	return c.Conn.Close()
}

type hijackTrackingWriter struct {
	http.ResponseWriter
	gateway  *Gateway
	viewerID int
	hijacked bool
}

func (w *hijackTrackingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *hijackTrackingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack unsupported")
	}
	conn, readWriter, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}
	w.hijacked = true
	tracked := &trackedConn{Conn: conn, gateway: w.gateway, viewerID: w.viewerID}
	w.gateway.mu.Lock()
	if w.gateway.closed {
		w.gateway.mu.Unlock()
		_ = tracked.Close()
		return nil, nil, errors.New("gateway closed")
	}
	w.gateway.active[tracked] = struct{}{}
	w.gateway.mu.Unlock()
	return tracked, readWriter, nil
}

func (g *Gateway) Close() {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return
	}
	g.closed = true
	g.tickets = map[string]ticketEntry{}
	g.ticketKeys = nil
	connections := make([]net.Conn, 0, len(g.active))
	for conn := range g.active {
		connections = append(connections, conn)
	}
	g.active = map[net.Conn]struct{}{}
	managed := g.managed
	g.managed = nil
	owners := make([]*deviceAgentOwner, 0, len(g.agentOwners))
	for _, owner := range g.agentOwners {
		if owner != nil {
			owners = append(owners, owner)
		}
	}
	g.agentOwners = map[string]*deviceAgentOwner{}
	g.mu.Unlock()
	for _, conn := range connections {
		_ = conn.Close()
	}
	if managed != nil {
		g.stopManaged(managed)
	}
	if len(owners) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), agentCleanupTimeout)
		for _, owner := range owners {
			g.stopDeviceAgent(ctx, owner.adbPath, owner.address)
		}
		cancel()
	}
}
