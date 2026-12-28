package usecase

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	coreActivePointerFile     = "core-active.json"
	resourceActivePointerFile = "resource-active.json"
)

func pointerFilePath(dataDir, name string) string {
	return filepath.Join(dataDir, name)
}

func activePointerPath(dataDir string, pointer MaintenanceActivePointer) string {
	path := strings.TrimSpace(pointer.Path)
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dataDir, filepath.FromSlash(path))
}

func readActivePointer(dataDir, name string) (MaintenanceActivePointer, bool) {
	var pointer MaintenanceActivePointer
	data, err := os.ReadFile(pointerFilePath(dataDir, name))
	if err != nil {
		return pointer, false
	}
	if json.Unmarshal(data, &pointer) != nil || strings.TrimSpace(pointer.Version) == "" || strings.TrimSpace(pointer.Path) == "" {
		return MaintenanceActivePointer{}, false
	}
	info, err := os.Stat(activePointerPath(dataDir, pointer))
	if err != nil || !info.IsDir() {
		return MaintenanceActivePointer{}, false
	}
	if filepath.IsAbs(pointer.Path) {
		if relative, relErr := filepath.Rel(dataDir, pointer.Path); relErr == nil && !strings.HasPrefix(relative, "..") {
			pointer.Path = filepath.ToSlash(relative)
		} else {
			pointer.Path = filepath.Base(pointer.Path)
		}
	}
	return pointer, true
}

func writeActivePointer(dataDir, name string, pointer MaintenanceActivePointer) error {
	data, err := json.Marshal(pointer)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(dataDir, "."+name+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, pointerFilePath(dataDir, name))
}

func ResolveActiveMaintenanceDirs(dataDir, coreFallback, resourceFallback string, resourceExplicit bool) (string, string) {
	coreDir := coreFallback
	resourceDir := resourceFallback
	corePointer, hasCore := readActivePointer(dataDir, coreActivePointerFile)
	if hasCore {
		coreDir = activePointerPath(dataDir, corePointer)
		if !resourceExplicit {
			resourceDir = coreDir
		}
	}
	resourcePointer, hasResource := readActivePointer(dataDir, resourceActivePointerFile)
	if hasResource && resourceBuiltForCore(dataDir, resourcePointer, coreDir) {
		resourceDir = activePointerPath(dataDir, resourcePointer)
	}
	return coreDir, resourceDir
}

func resourceBuiltForCore(dataDir string, pointer MaintenanceActivePointer, coreDir string) bool {
	manifest, ok := readResourceManifest(activePointerPath(dataDir, pointer))
	if !ok || strings.TrimSpace(manifest.BaseCorePath) == "" {
		return true
	}
	return filepath.Clean(manifest.BaseCorePath) == filepath.Clean(coreDir)
}

func publishVersionedDir(stagingDir, targetDir string) error {
	if strings.TrimSpace(stagingDir) == "" || strings.TrimSpace(targetDir) == "" {
		return errors.New("invalid version directory")
	}
	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(targetDir); err == nil {
		backup := targetDir + ".previous"
		_ = os.RemoveAll(backup)
		if err := os.Rename(targetDir, backup); err != nil {
			return err
		}
		if err := os.Rename(stagingDir, targetDir); err != nil {
			_ = os.Rename(backup, targetDir)
			return err
		}
		_ = os.RemoveAll(backup)
		return nil
	}
	return os.Rename(stagingDir, targetDir)
}
