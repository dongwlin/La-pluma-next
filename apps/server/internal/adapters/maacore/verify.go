package maacore

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

func VerifyLibrary(libraryPath, userDir, resourceRoot string) (string, error) {
	if strings.TrimSpace(libraryPath) == "" || strings.TrimSpace(userDir) == "" || strings.TrimSpace(resourceRoot) == "" {
		return "", errors.New("maacore: library path, user dir and resource root are required")
	}
	core, err := maa.Open(maa.Config{
		LibraryPath: libraryPath, UserDir: userDir, ResourceRoot: resourceRoot,
	})
	if err != nil {
		return "", fmt.Errorf("Core 必需符号或版本验证失败: %w", err)
	}
	version := core.Version()
	if strings.TrimSpace(version) == "" {
		_ = core.Close()
		return "", errors.New("Core 版本字符串为空")
	}
	if err := core.Close(); err != nil {
		return "", fmt.Errorf("Core 释放失败: %w", err)
	}
	return version, nil
}
