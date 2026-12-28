//go:build windows

package preview

import (
	"os/exec"
	"time"
)

func configureAgentProcessGroup(cmd *exec.Cmd) {}

func terminateAgentProcessGroup(cmd *exec.Cmd, done <-chan struct{}) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	if done != nil {
		select {
		case <-done:
			return
		case <-time.After(agentProcessKillGrace):
		}
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}
