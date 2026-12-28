//go:build !windows

package preview

import (
	"os/exec"
	"syscall"
	"time"
)

func configureAgentProcessGroup(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateAgentProcessGroup(cmd *exec.Cmd, done <-chan struct{}) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	signalGroup := func(signal syscall.Signal) {
		if pid > 0 {
			if err := syscall.Kill(-pid, signal); err == nil {
				return
			}
		}
		_ = cmd.Process.Signal(signal)
	}
	signalGroup(syscall.SIGTERM)
	if done != nil {
		select {
		case <-done:
			signalGroup(syscall.SIGKILL)
			return
		case <-time.After(agentProcessKillGrace):
		}
	}
	signalGroup(syscall.SIGKILL)
	if done != nil {
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}
