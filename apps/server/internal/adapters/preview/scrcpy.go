package preview

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	adbProbeTimeout   = 5 * time.Second
	adbConnectTimeout = 5 * time.Second
	adbCommandTimeout = 5 * time.Second
	adbPushTimeout    = 20 * time.Second
	adbCleanupTimeout = 2 * time.Second
	serverConnectWait = 10 * time.Second
	streamHeaderWait  = 10 * time.Second
	dummyByteTimeout  = 500 * time.Millisecond
	processKillGrace  = scrcpyProcessKillGrace
	codecIDH264       = 0x68323634
)

type tailBuffer struct {
	mu   sync.Mutex
	data []byte
	max  int
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > b.max {
		b.data = append([]byte(nil), b.data[len(b.data)-b.max:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) message() string {
	b.mu.Lock()
	data := append([]byte(nil), b.data...)
	b.mu.Unlock()
	lines := strings.Split(string(data), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := strings.TrimSpace(lines[index])
		if line != "" {
			if len(line) > 300 {
				line = line[:300]
			}
			return line
		}
	}
	return ""
}

type scrcpyProcess struct {
	cmd    *exec.Cmd
	done   chan struct{}
	output *tailBuffer
	mu     sync.Mutex
	err    error
}

func (p *scrcpyProcess) waitError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *scrcpyProcess) message() string {
	message := p.output.message()
	if message != "" {
		return message
	}
	if err := p.waitError(); err != nil {
		return err.Error()
	}
	return "进程已退出"
}

func (p *scrcpyProcess) stop() {
	if p == nil || p.cmd == nil {
		return
	}
	select {
	case <-p.done:
		return
	default:
	}
	terminateProcessGroup(p.cmd, p.done)
}

func componentFault(detail string, cause error) *fault.Error {
	return fault.Wrap(fault.Unavailable("preview.scrcpy_unavailable", "实时预览组件启动失败", detail), cause)
}

func deviceFault(detail string) *fault.Error {
	return fault.Unavailable("preview.device_unavailable", "实时预览设备不可用", detail)
}

func runADB(ctx context.Context, adbPath, address string, args ...string) (string, error) {
	commandArgs := append([]string{"-s", address}, args...)
	command := exec.CommandContext(ctx, adbPath, commandArgs...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	output := strings.TrimSpace(stdout.String())
	if err != nil && output == "" {
		output = strings.TrimSpace(stderr.String())
	}
	return output, err
}

func adbState(ctx context.Context, adbPath, address string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, adbProbeTimeout)
	defer cancel()
	output, err := runADB(callCtx, adbPath, address, "get-state")
	return strings.TrimSpace(output), err
}

func isHostPortAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return false
	}
	_, err = strconv.Atoi(port)
	return err == nil
}

func classifyDeviceState(state string, err error) string {
	combined := strings.ToLower(state)
	if err != nil {
		combined += " " + strings.ToLower(err.Error())
	}
	switch {
	case strings.Contains(combined, "unauthorized"):
		return "ADB 设备未授权，请在设备上确认调试授权"
	case strings.Contains(combined, "offline"):
		return "ADB 设备离线，请检查设备连接与地址"
	case strings.Contains(combined, "permission"):
		return "ADB 无权访问设备，请检查设备授权与连接状态"
	default:
		return "ADB 设备未就绪，请检查连接地址、网络与授权"
	}
}

func waitADBDevice(ctx context.Context, adbPath, address string) *fault.Error {
	state, stateErr := adbState(ctx, adbPath, address)
	if stateErr == nil && state == "device" {
		return nil
	}
	if isHostPortAddress(address) {
		connectCtx, cancel := context.WithTimeout(ctx, adbConnectTimeout)
		_ = exec.CommandContext(connectCtx, adbPath, "connect", address).Run()
		cancel()
	}
	deadline := time.Now().Add(adbProbeTimeout)
	for {
		state, stateErr = adbState(ctx, adbPath, address)
		if stateErr == nil && state == "device" {
			return nil
		}
		if ctx.Err() != nil {
			return deviceFault("等待 ADB 设备就绪已取消")
		}
		if time.Now().After(deadline) {
			return deviceFault(classifyDeviceState(state, stateErr))
		}
		select {
		case <-ctx.Done():
			return deviceFault("等待 ADB 设备就绪已取消")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func ensureScrcpyServer(ctx context.Context, adbPath, address string) error {
	probeCtx, cancelProbe := context.WithTimeout(ctx, adbCommandTimeout)
	sizeOutput, sizeErr := runADB(probeCtx, adbPath, address, "shell", "stat", "-c", "%s", scrcpyRemotePath)
	cancelProbe()
	if sizeErr == nil {
		if size, parseErr := strconv.ParseInt(strings.TrimSpace(sizeOutput), 10, 64); parseErr == nil && size == int64(len(scrcpyServerBinary)) {
			return nil
		}
	}
	file, err := os.CreateTemp("", "la-pluma-scrcpy-server-*")
	if err != nil {
		return err
	}
	path := file.Name()
	defer func() { _ = os.Remove(path) }()
	if _, err := file.Write(scrcpyServerBinary); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	pushCtx, cancelPush := context.WithTimeout(ctx, adbPushTimeout)
	_, pushErr := runADB(pushCtx, adbPath, address, "push", path, scrcpyRemotePath)
	cancelPush()
	return pushErr
}

func generateScid() uint32 {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return binary.BigEndian.Uint32(raw[:]) & 0x7fffffff
	}
	return uint32(time.Now().UnixNano()) & 0x7fffffff
}

func startScrcpyProcess(adbPath, address string, scid uint32, options optionsForProcess, tunnelForward bool) (*scrcpyProcess, error) {
	args := []string{
		"-s", address,
		"shell",
		"CLASSPATH=" + scrcpyRemotePath,
		"app_process",
		"/",
		"com.genymobile.scrcpy.Server",
		scrcpyVersion,
		fmt.Sprintf("scid=%08x", scid),
		"log_level=error",
		"audio=false",
		"video_codec=h264",
		fmt.Sprintf("max_fps=%d", options.maxFPS),
		fmt.Sprintf("max_size=%d", options.maxSize),
		fmt.Sprintf("video_bit_rate=%d", options.bitrate),
		"control=true",
		"clipboard_autosync=false",
		"power_on=true",
	}
	if tunnelForward {
		args = append(args, "tunnel_forward=true")
	}
	command := exec.Command(adbPath, args...)
	output := newTailBuffer(8192)
	command.Stdout = output
	command.Stderr = output
	configureProcessGroup(command)
	if err := command.Start(); err != nil {
		return nil, err
	}
	process := &scrcpyProcess{cmd: command, done: make(chan struct{}), output: output}
	go func() {
		waitErr := command.Wait()
		process.mu.Lock()
		process.err = waitErr
		process.mu.Unlock()
		close(process.done)
	}()
	return process, nil
}

func (s *previewSession) setupScrcpy(ctx context.Context) *fault.Error {
	if waitErr := waitADBDevice(ctx, s.adbPath, s.address); waitErr != nil {
		return waitErr
	}
	if err := ensureScrcpyServer(ctx, s.adbPath, s.address); err != nil {
		return componentFault("无法部署内置 scrcpy-server 到设备", err)
	}
	s.scid = generateScid()
	s.socketName = fmt.Sprintf("scrcpy_%08x", s.scid)
	options := optionsForProcess{maxFPS: s.options.MaxFPS, maxSize: s.options.MaxSize, bitrate: s.options.Bitrate}
	handled, reverseErr := s.tryReverseTunnel(ctx, options)
	if handled {
		return reverseErr
	}
	if s.gateway.logger != nil {
		s.gateway.logger.Debug("adb reverse unavailable, falling back to adb forward", "sessionId", s.id)
	}
	return s.tryForwardTunnel(ctx, options)
}

type optionsForProcess struct {
	maxFPS  int
	maxSize int
	bitrate int
}

func (s *previewSession) tryReverseTunnel(ctx context.Context, options optionsForProcess) (bool, *fault.Error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return true, componentFault("无法建立本机预览隧道", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	reverseCtx, cancelReverse := context.WithTimeout(ctx, adbCommandTimeout)
	_, reverseErr := runADB(reverseCtx, s.adbPath, s.address, "reverse", "localabstract:"+s.socketName, "tcp:"+strconv.Itoa(port))
	cancelReverse()
	if reverseErr != nil {
		_ = listener.Close()
		return false, nil
	}
	s.tunnelKind = "reverse"
	s.listener = listener
	process, startErr := startScrcpyProcess(s.adbPath, s.address, s.scid, options, false)
	if startErr != nil {
		return true, componentFault("scrcpy-server 启动失败", startErr)
	}
	s.process = process
	videoConn, controlConn, acceptErr := s.acceptTunnelConnections(ctx, listener, process)
	if acceptErr != nil {
		return true, componentFault("scrcpy-server 未建立视频与控制连接", acceptErr)
	}
	s.videoConn = videoConn
	s.controlConn = controlConn
	return true, s.readScrcpyHeader(ctx)
}

func (s *previewSession) acceptTunnelConnections(ctx context.Context, listener net.Listener, process *scrcpyProcess) (net.Conn, net.Conn, error) {
	type result struct {
		conns []net.Conn
		err   error
	}
	resultCh := make(chan result, 1)
	go func() {
		conns := make([]net.Conn, 0, 2)
		for index := 0; index < 2; index++ {
			conn, err := listener.Accept()
			if err != nil {
				for _, accepted := range conns {
					_ = accepted.Close()
				}
				resultCh <- result{err: err}
				return
			}
			conns = append(conns, conn)
		}
		resultCh <- result{conns: conns}
	}()
	timer := time.NewTimer(serverConnectWait)
	defer timer.Stop()
	select {
	case outcome := <-resultCh:
		if outcome.err != nil {
			return nil, nil, outcome.err
		}
		return outcome.conns[0], outcome.conns[1], nil
	case <-process.done:
		_ = listener.Close()
		return nil, nil, fmt.Errorf("scrcpy-server 已退出：%s", process.message())
	case <-ctx.Done():
		_ = listener.Close()
		return nil, nil, ctx.Err()
	case <-timer.C:
		_ = listener.Close()
		return nil, nil, errors.New("等待 scrcpy-server 连接超时")
	}
}

func (s *previewSession) tryForwardTunnel(ctx context.Context, options optionsForProcess) *fault.Error {
	forwardCtx, cancelForward := context.WithTimeout(ctx, adbCommandTimeout)
	output, forwardErr := runADB(forwardCtx, s.adbPath, s.address, "forward", "tcp:0", "localabstract:"+s.socketName)
	cancelForward()
	if forwardErr != nil {
		return componentFault("无法建立设备预览转发隧道", forwardErr)
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	port, parseErr := strconv.Atoi(strings.TrimSpace(lines[len(lines)-1]))
	if parseErr != nil || port <= 0 || port > 65535 {
		return componentFault("无法解析设备预览转发端口", parseErr)
	}
	s.tunnelKind = "forward"
	s.tunnelPort = port
	process, startErr := startScrcpyProcess(s.adbPath, s.address, s.scid, options, true)
	if startErr != nil {
		return componentFault("scrcpy-server 启动失败", startErr)
	}
	s.process = process
	videoConn, videoErr := s.dialForwardConnection(ctx, port, process, true)
	if videoErr != nil {
		return componentFault("无法连接 scrcpy-server 视频通道", videoErr)
	}
	s.videoConn = videoConn
	controlConn, controlErr := s.dialForwardConnection(ctx, port, process, false)
	if controlErr != nil {
		return componentFault("无法连接 scrcpy-server 控制通道", controlErr)
	}
	s.controlConn = controlConn
	return s.readScrcpyHeader(ctx)
}

func (s *previewSession) dialForwardConnection(ctx context.Context, port int, process *scrcpyProcess, expectDummy bool) (net.Conn, error) {
	address := "127.0.0.1:" + strconv.Itoa(port)
	deadline := time.Now().Add(serverConnectWait)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		select {
		case <-process.done:
			return nil, fmt.Errorf("scrcpy-server 已退出：%s", process.message())
		default:
		}
		conn, err := net.DialTimeout("tcp4", address, 300*time.Millisecond)
		if err == nil {
			if !expectDummy {
				return conn, nil
			}
			_ = conn.SetReadDeadline(time.Now().Add(dummyByteTimeout))
			byteBuffer := make([]byte, 1)
			_, readErr := io.ReadFull(conn, byteBuffer)
			_ = conn.SetReadDeadline(time.Time{})
			if readErr == nil {
				return conn, nil
			}
			_ = conn.Close()
		}
		if time.Now().After(deadline) {
			return nil, errors.New("连接 scrcpy-server 隧道超时")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-process.done:
			return nil, fmt.Errorf("scrcpy-server 已退出：%s", process.message())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func readFullWithContext(ctx context.Context, conn net.Conn, buffer []byte) error {
	deadline := time.Now().Add(streamHeaderWait)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	_ = conn.SetReadDeadline(deadline)
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetReadDeadline(time.Now())
	})
	defer stop()
	_, err := io.ReadFull(conn, buffer)
	_ = conn.SetReadDeadline(time.Time{})
	return err
}

func (s *previewSession) readScrcpyHeader(ctx context.Context) *fault.Error {
	deviceName := make([]byte, 64)
	if err := readFullWithContext(ctx, s.videoConn, deviceName); err != nil {
		return componentFault("读取 scrcpy-server 设备信息失败", err)
	}
	codecBytes := make([]byte, 4)
	if err := readFullWithContext(ctx, s.videoConn, codecBytes); err != nil {
		return componentFault("读取 scrcpy-server 视频编码信息失败", err)
	}
	codecID := binary.BigEndian.Uint32(codecBytes)
	switch codecID {
	case codecIDH264:
	case 0:
		return componentFault("scrcpy-server 未启用视频流", errors.New("video stream disabled"))
	case 1:
		return componentFault("scrcpy-server 视频流配置失败", errors.New("video stream configuration error"))
	default:
		return componentFault("scrcpy-server 返回了不支持的视频编码", fmt.Errorf("codec id 0x%08x", codecID))
	}
	header := make([]byte, 12)
	if err := readFullWithContext(ctx, s.videoConn, header); err != nil {
		return componentFault("读取 scrcpy-server 视频会话信息失败", err)
	}
	if header[0]&sessionHeaderFlagMask == 0 {
		return componentFault("scrcpy-server 未返回视频会话信息", errors.New("missing session header"))
	}
	width := binary.BigEndian.Uint32(header[4:8])
	height := binary.BigEndian.Uint32(header[8:12])
	if width == 0 || height == 0 || width > 0xffff || height > 0xffff {
		return componentFault("scrcpy-server 返回了无效的视频尺寸", errors.New("invalid video size"))
	}
	s.setVideoSize(width, height)
	return nil
}
