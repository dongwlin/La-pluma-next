package preview

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	agentAdbReadyTimeout   = 10 * time.Second
	agentDeployTimeout     = 20 * time.Second
	agentOnlineTimeout     = 15 * time.Second
	agentPollInterval      = 300 * time.Millisecond
	agentAdbConnectTimeout = 5 * time.Second
	agentAdbProbeTimeout   = 5 * time.Second
	agentCleanupTimeout    = 5 * time.Second
	agentProcessKillGrace  = 500 * time.Millisecond
	agentWebRTCPort        = 50000
)

var (
	agentDeployTimeoutErr  = errors.New("agent deploy timed out")
	excludedHostInterfaces = regexp.MustCompile(`^(docker|br-|veth|virbr|waydroid)`)
)

type deviceAgentOwner struct {
	address  string
	deviceID string
	adbPath  string
}

type agentProcess struct {
	cmd     *exec.Cmd
	done    chan struct{}
	logFile *os.File
	mu      sync.Mutex
	exitErr error
}

func (p *agentProcess) err() error {
	if p == nil {
		return errors.New("agent process is missing")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitErr
}

func terminateAgentProcess(process *agentProcess) {
	if process == nil {
		return
	}
	terminateAgentProcessGroup(process.cmd, process.done)
}

func (g *Gateway) startAgentProcess(scriptPath, adbPath, address, deviceID, hostIP string) (*agentProcess, error) {
	logFile, err := os.OpenFile(filepath.Join(g.dir, "la-pluma-webrtc-agent.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.New("无法打开 Agent 日志")
	}
	signalingURL := "ws://" + net.JoinHostPort(hostIP, strconv.Itoa(g.port))
	command := exec.Command("bash", scriptPath, address,
		"-id", deviceID,
		"-signaling", signalingURL,
		"-ice-servers", "",
		"-webrtc-port", strconv.Itoa(agentWebRTCPort),
	)
	command.Dir = filepath.Join(g.dir, "agentd")
	command.Env = config.Environ(
		"ADB_PATH="+adbPath,
		"PATH="+filepath.Dir(adbPath)+":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:"+config.EnvValue("PATH"),
	)
	command.Stdout = logFile
	command.Stderr = logFile
	configureAgentProcessGroup(command)
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return nil, err
	}
	process := &agentProcess{cmd: command, done: make(chan struct{}), logFile: logFile}
	go func() {
		err := command.Wait()
		process.mu.Lock()
		process.exitErr = err
		process.mu.Unlock()
		_ = logFile.Close()
		close(process.done)
	}()
	return process, nil
}

func (g *Gateway) waitAgentDeploy(ctx context.Context, process *agentProcess, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-process.done:
		if err := process.err(); err != nil {
			return fmt.Errorf("Agent 启动脚本执行失败: %w", err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return agentDeployTimeoutErr
	}
}

func (g *Gateway) ensureDeviceAgent(ctx context.Context, upstreamToken, deviceID, adbPath, address string) *fault.Error {
	deviceID = strings.TrimSpace(deviceID)
	adbPath = strings.TrimSpace(adbPath)
	address = strings.TrimSpace(address)
	if deviceID == "" || address == "" {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "缺少设备连接信息，请先在执行配置中填写 ADB 地址")
	}
	g.agentMu.Lock()
	defer g.agentMu.Unlock()
	if g.isClosed() {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	online, err := g.deviceOnline(ctx, upstreamToken, deviceID)
	if err == nil && online {
		return nil
	}
	if err != nil {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "读取上游设备列表失败")
	}
	if adbPath == "" {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "缺少 ADB 可执行文件路径，请先在执行配置中填写")
	}
	scriptPath := filepath.Join(g.dir, "agentd", "run.sh")
	if info, statErr := os.Stat(scriptPath); g.dir == "" || statErr != nil || info.IsDir() {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 未预装", "未找到预装的 Agent 启动脚本；请部署 ScrcpyOverWebRTC 组件")
	}
	hostIP, ipErr := g.resolveHostIP(address)
	if ipErr != nil {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", ipErr.Error())
	}
	adbCtx, cancelAdb := context.WithTimeout(ctx, agentAdbReadyTimeout)
	adbErr := waitAdbDevice(adbCtx, adbPath, address)
	cancelAdb()
	if adbErr != nil {
		if g.isClosed() {
			return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
		}
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", adbErr.Error())
	}
	if g.isClosed() {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	process, startErr := g.startAgentProcess(scriptPath, adbPath, address, deviceID, hostIP)
	if startErr != nil {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "Agent 启动脚本启动失败")
	}
	deployErr := g.waitAgentDeploy(ctx, process, agentDeployTimeout)
	if deployErr != nil {
		terminateAgentProcess(process)
		g.stopDeviceAgent(context.Background(), adbPath, address)
		if errors.Is(deployErr, agentDeployTimeoutErr) || ctx.Err() != nil {
			return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 启动超时", "Agent 启动脚本执行超时")
		}
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "Agent 启动脚本执行失败")
	}
	onlineErr := g.waitAgentOnline(ctx, upstreamToken, deviceID, adbPath, address, agentOnlineTimeout)
	if onlineErr != nil {
		terminateAgentProcess(process)
		g.stopDeviceAgent(context.Background(), adbPath, address)
		if g.isClosed() {
			return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
		}
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 启动超时", "设备端 Agent 未在上游上线，请检查设备 ADB 与预览组件")
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		g.stopDeviceAgent(context.Background(), adbPath, address)
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	if g.agentOwners == nil {
		g.agentOwners = map[string]*deviceAgentOwner{}
	}
	g.agentOwners[deviceID] = &deviceAgentOwner{address: address, deviceID: deviceID, adbPath: adbPath}
	g.mu.Unlock()
	return nil
}

func (g *Gateway) waitAgentOnline(ctx context.Context, token, deviceID, adbPath, address string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if g.isClosed() {
			return errors.New("preview gateway closed")
		}
		online, err := g.deviceOnline(ctx, token, deviceID)
		if err == nil && online {
			running, runErr := deviceAgentRunning(ctx, adbPath, address)
			if runErr == nil && running {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return errors.New("设备端 Agent 未在上游上线")
		}
		wait := agentPollInterval
		if remaining := time.Until(deadline); remaining < wait {
			wait = remaining
		}
		if wait <= 0 {
			return errors.New("设备端 Agent 未在上游上线")
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func deviceAgentRunning(ctx context.Context, adbPath, address string) (bool, error) {
	callCtx, cancel := context.WithTimeout(ctx, agentAdbProbeTimeout)
	defer cancel()
	output, err := exec.CommandContext(callCtx, adbPath, "-s", address, "shell", "ps -A | grep cloudphone-agent || true").Output()
	if err != nil {
		return false, err
	}
	return strings.Contains(string(output), "cloudphone-agent"), nil
}

func (g *Gateway) stopDeviceAgent(parent context.Context, adbPath, address string) {
	adbPath = strings.TrimSpace(adbPath)
	address = strings.TrimSpace(address)
	if adbPath == "" || address == "" {
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, agentCleanupTimeout)
	defer cancel()
	for _, command := range []string{
		"pkill -f cloudphone-agent || true",
		"pkill -f com.android.helper.CoreService || true",
		"pkill -f scrcpy.Server || true",
	} {
		if ctx.Err() != nil {
			return
		}
		_ = exec.CommandContext(ctx, adbPath, "-s", address, "shell", command).Run()
	}
}

func (g *Gateway) deviceOnline(ctx context.Context, token, deviceID string) (bool, error) {
	list, err := g.upstreamDeviceList(ctx, token)
	if err != nil {
		return false, err
	}
	for _, item := range list {
		switch typed := item.(type) {
		case string:
			if strings.TrimSpace(typed) == deviceID {
				return true, nil
			}
		case map[string]any:
			id := ""
			for _, key := range []string{"device_id", "id"} {
				if text, ok := typed[key].(string); ok && strings.TrimSpace(text) != "" {
					id = strings.TrimSpace(text)
					break
				}
			}
			if id != deviceID {
				continue
			}
			if raw, ok := typed["online"]; ok {
				if online, ok := raw.(bool); ok {
					return online, nil
				}
			}
			return true, nil
		}
	}
	return false, nil
}

func waitAdbDevice(ctx context.Context, adbPath, address string) error {
	if isHostPort(address) {
		connectCtx, cancel := context.WithTimeout(ctx, agentAdbConnectTimeout)
		_ = exec.CommandContext(connectCtx, adbPath, "connect", address).Run()
		cancel()
	}
	deadline := time.Now().Add(agentAdbReadyTimeout)
	for {
		if ctx.Err() != nil {
			return errors.New("等待 ADB 设备就绪已取消")
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errors.New("ADB 设备未就绪，请检查设备连接与授权")
		}
		probeTimeout := agentAdbProbeTimeout
		if remaining < probeTimeout {
			probeTimeout = remaining
		}
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		output, err := exec.CommandContext(probeCtx, adbPath, "-s", address, "get-state").Output()
		cancel()
		if err == nil && strings.TrimSpace(string(output)) == "device" {
			return nil
		}
		if ctx.Err() != nil {
			return errors.New("等待 ADB 设备就绪已取消")
		}
		if time.Now().After(deadline) {
			return errors.New("ADB 设备未就绪，请检查设备连接与授权")
		}
		wait := agentPollInterval
		if early := time.Until(deadline); early < wait {
			wait = early
		}
		if wait <= 0 {
			return errors.New("ADB 设备未就绪，请检查设备连接与授权")
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.New("等待 ADB 设备就绪已取消")
		case <-timer.C:
		}
	}
}

func isHostPort(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return false
	}
	_, err = strconv.Atoi(port)
	return err == nil
}

func (g *Gateway) resolveHostIP(address string) (string, error) {
	if g.hostIP != "" {
		ip := net.ParseIP(g.hostIP)
		if ip == nil || ip.To4() == nil {
			return "", errors.New("LA_PLUMA_WEBRTC_HOST_IP 必须是宿主机 IPv4 地址")
		}
		return ip.To4().String(), nil
	}
	targetHost := address
	if host, _, err := net.SplitHostPort(address); err == nil {
		targetHost = host
	}
	targetIP := net.ParseIP(strings.Trim(targetHost, "[]")).To4()
	type candidate struct {
		name string
		ip   string
		net  *net.IPNet
	}
	candidates := []candidate{}
	interfaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range interfaces {
			if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
				continue
			}
			addrs, addrErr := iface.Addrs()
			if addrErr != nil {
				continue
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok || ipNet.IP.To4() == nil {
					continue
				}
				candidates = append(candidates, candidate{name: iface.Name, ip: ipNet.IP.To4().String(), net: ipNet})
			}
		}
	}
	if targetIP != nil {
		for _, item := range candidates {
			if item.net.Contains(targetIP) {
				return item.ip, nil
			}
		}
	}
	for _, item := range candidates {
		if !excludedHostInterfaces.MatchString(item.name) {
			return item.ip, nil
		}
	}
	if len(candidates) > 0 {
		return candidates[0].ip, nil
	}
	return "127.0.0.1", nil
}
