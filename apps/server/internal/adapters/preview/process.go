package preview

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

func (g *Gateway) ensureUpstream(ctx context.Context) *fault.Error {
	if g.probe(ctx) {
		return nil
	}
	return g.startManagedServer(ctx)
}

func resolveAssetsPath(dir string) (string, error) {
	legacy := filepath.Join(dir, "assets", "v1")
	if _, err := os.Stat(legacy); err == nil {
		return legacy, nil
	}
	release := filepath.Join(dir, "assets")
	if info, err := os.Stat(filepath.Join(release, "index.html")); err == nil && !info.IsDir() {
		return release, nil
	}
	return "", errors.New("assets directory missing")
}

func (g *Gateway) startManagedServer(ctx context.Context) *fault.Error {
	g.lifecycleMu.Lock()
	defer g.lifecycleMu.Unlock()
	if g.probe(ctx) {
		return nil
	}
	g.mu.Lock()
	closed := g.closed
	existing := g.managed
	g.mu.Unlock()
	if closed {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "服务正在关闭")
	}
	if existing != nil {
		select {
		case <-existing.done:
		default:
			if g.waitReady(ctx, 15*time.Second) == nil {
				return nil
			}
			return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "信令服务启动超时")
		}
	}
	if g.dir == "" {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "未找到预装的信令服务；请改用快照模式或在外部启动 ScrcpyOverWebRTC")
	}
	binaryPath := filepath.Join(g.dir, "bin", platformDir(), "webrtc-signaling")
	if info, err := os.Stat(binaryPath); err != nil || info.IsDir() {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "未找到预装的信令服务；请改用快照模式或在外部启动 ScrcpyOverWebRTC")
	}
	assetsPath, assetsErr := resolveAssetsPath(g.dir)
	if assetsErr != nil {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "预装信令服务缺少静态资源目录")
	}
	if err := os.MkdirAll(g.dir, 0o755); err != nil {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "无法准备预览运行目录")
	}
	logFile, err := os.OpenFile(filepath.Join(g.dir, "la-pluma-webrtc-server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "无法打开预览服务日志")
	}
	command := exec.Command(binaryPath,
		"-host", "0.0.0.0", "-port", strconv.Itoa(g.port),
		"-assets", assetsPath, "-ice_servers", "", "-tls=false",
	)
	command.Dir = g.dir
	command.Env = config.Environ("PORT=" + strconv.Itoa(g.port))
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "预装信令服务启动失败")
	}
	managed := &managedServer{cmd: command, logFile: logFile, done: make(chan struct{})}
	g.mu.Lock()
	g.managed = managed
	g.mu.Unlock()
	go func() {
		_ = command.Wait()
		close(managed.done)
		g.mu.Lock()
		if g.managed == managed {
			g.managed = nil
		}
		_ = logFile.Close()
		g.mu.Unlock()
	}()
	if err := g.waitReady(ctx, 15*time.Second); err != nil {
		g.stopManaged(managed)
		return fault.Unavailable("preview.signaling_unavailable", "实时预览服务不可用", "信令服务启动失败或超时")
	}
	return nil
}

func (g *Gateway) waitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if g.probe(ctx) {
			return nil
		}
		g.mu.Lock()
		managed := g.managed
		g.mu.Unlock()
		if managed != nil {
			select {
			case <-managed.done:
				return os.ErrProcessDone
			default:
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return context.DeadlineExceeded
}

func (g *Gateway) stopManaged(managed *managedServer) {
	if managed == nil {
		return
	}
	if managed.cmd != nil && managed.cmd.Process != nil {
		_ = managed.cmd.Process.Signal(syscall.SIGTERM)
	}
	select {
	case <-managed.done:
		return
	case <-time.After(500 * time.Millisecond):
	}
	if managed.cmd != nil && managed.cmd.Process != nil {
		_ = managed.cmd.Process.Kill()
	}
	select {
	case <-managed.done:
	case <-time.After(2 * time.Second):
	}
}

func platformDir() string {
	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "amd64"
	case "arm64":
		arch = "arm64"
	}
	return runtime.GOOS + "_" + arch
}
