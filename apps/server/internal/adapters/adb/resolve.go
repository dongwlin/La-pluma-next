package adb

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func ResolveADBPath(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", errors.New("adb path is empty")
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed), nil
	}
	if strings.ContainsAny(trimmed, `/\`) {
		absolute, err := filepath.Abs(trimmed)
		if err != nil {
			return "", fmt.Errorf("adb path cannot be resolved: %w", err)
		}
		resolved, err := exec.LookPath(absolute)
		if err != nil {
			return "", fmt.Errorf("adb executable not found or not executable: %w", err)
		}
		return resolved, nil
	}
	found, err := exec.LookPath(trimmed)
	if err != nil {
		return "", fmt.Errorf("adb command not found in PATH: %w", err)
	}
	absolute, err := filepath.Abs(found)
	if err != nil {
		return "", fmt.Errorf("adb path cannot be resolved: %w", err)
	}
	return absolute, nil
}

func (a *Adapter) ResolveADBPath(value string) (string, error) {
	return ResolveADBPath(value)
}
