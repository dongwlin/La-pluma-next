package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maacore"
)

func VerifyCore(coreDir, resourceDir string) (string, error) {
	coreDir = strings.TrimSpace(coreDir)
	if coreDir == "" {
		return "", errors.New("core verify: --dir is required")
	}
	cleanedCore, absErr := filepath.Abs(coreDir)
	if absErr != nil {
		return "", errors.New("core verify: directory invalid")
	}
	info, err := os.Stat(cleanedCore)
	if err != nil || !info.IsDir() {
		return "", errors.New("core verify: directory not found")
	}
	libraryPath := resolveCoreLibrary(cleanedCore)
	if libraryPath == "" {
		return "", errors.New("core verify: core library not found")
	}
	if info, statErr := os.Stat(libraryPath); statErr != nil || info.IsDir() {
		return "", errors.New("core verify: core library not found")
	}
	cleanedResource := strings.TrimSpace(resourceDir)
	if cleanedResource != "" {
		absoluteResource, resourceErr := filepath.Abs(cleanedResource)
		if resourceErr != nil {
			return "", errors.New("core verify: resource directory invalid")
		}
		cleanedResource = absoluteResource
	}
	resourceRoot := resolveResourceRoot(cleanedResource, cleanedCore)
	if resourceRoot == "" {
		return "", errors.New("core verify: resource root not found")
	}
	if info, statErr := os.Stat(filepath.Join(resourceRoot, "resource")); statErr != nil || !info.IsDir() {
		return "", errors.New("core verify: resource directory not found")
	}
	userDir, err := os.MkdirTemp("", "lpn-core-verify-*")
	if err != nil {
		return "", errors.New("core verify: user dir unavailable")
	}
	defer func() { _ = os.RemoveAll(userDir) }()
	return maacore.VerifyLibrary(libraryPath, userDir, resourceRoot)
}
