package preview

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	agentStartTimeout = 25 * time.Second
	agentPollInterval = 300 * time.Millisecond
	agentWebRTCPort   = 50000
)

var excludedHostInterfaces = regexp.MustCompile(`^(docker|br-|veth|virbr|waydroid)`)

func (g *Gateway) ensureDeviceAgent(ctx context.Context, upstreamToken, deviceID, adbPath, address string) *fault.Error {
	deviceID = strings.TrimSpace(deviceID)
	adbPath = strings.TrimSpace(adbPath)
	address = strings.TrimSpace(address)
	if deviceID == "" || address == "" {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "缺少设备连接信息，请先在执行配置中填写 ADB 地址")
	}
	g.agentMu.Lock()
	defer g.agentMu.Unlock()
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
	runCtx, cancel := context.WithTimeout(ctx, agentStartTimeout)
	defer cancel()
	if err := waitAdbDevice(runCtx, adbPath, address); err != nil {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", err.Error())
	}
	if err := g.runDeviceAgent(runCtx, scriptPath, adbPath, address, deviceID, hostIP); err != nil {
		return err
	}
	for {
		online, err := g.deviceOnline(runCtx, upstreamToken, deviceID)
		if err == nil && online {
			return nil
		}
		select {
		case <-runCtx.Done():
			return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 启动超时", "设备端 Agent 未在上游上线，请检查设备 ADB 与预览组件")
		case <-time.After(agentPollInterval):
		}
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

func (g *Gateway) runDeviceAgent(ctx context.Context, scriptPath, adbPath, address, deviceID, hostIP string) *fault.Error {
	logFile, err := os.OpenFile(filepath.Join(g.dir, "la-pluma-webrtc-agent.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "无法打开 Agent 日志")
	}
	defer logFile.Close()
	signalingURL := "ws://" + net.JoinHostPort(hostIP, strconv.Itoa(g.port))
	command := exec.CommandContext(ctx, "bash", scriptPath, address,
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
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 启动超时", "Agent 启动脚本执行超时")
		}
		return fault.Unavailable("preview.agent_unavailable", "设备端预览 Agent 不可用", "Agent 启动脚本执行失败")
	}
	return nil
}

func waitAdbDevice(ctx context.Context, adbPath, address string) error {
	if isHostPort(address) {
		connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = exec.CommandContext(connectCtx, adbPath, "connect", address).Run()
		cancel()
	}
	deadline := time.Now().Add(agentStartTimeout)
	for {
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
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
		select {
		case <-ctx.Done():
			return errors.New("等待 ADB 设备就绪已取消")
		case <-time.After(250 * time.Millisecond):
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
