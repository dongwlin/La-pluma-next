package usecase

import (
	"io"
	"os"
	"path/filepath"
)

func (s *MaintenanceService) mergeResourceBase(stagedDir string) {
	if stagedDir == "" {
		return
	}
	seen := map[string]bool{}
	for _, root := range []string{s.baseResourceDir, s.resourceDir, s.coreDir} {
		root = filepath.Clean(root)
		if root == "" || root == "." || seen[root] {
			continue
		}
		seen[root] = true
		s.mergeResourceTree(root, stagedDir)
	}
}

func (s *MaintenanceService) mergeResourceTree(baseRoot, stagedDir string) {
	baseResource := filepath.Join(baseRoot, "resource")
	info, err := os.Stat(baseResource)
	if err != nil || !info.IsDir() {
		return
	}
	targetResource := filepath.Join(stagedDir, "resource")
	_ = filepath.WalkDir(baseResource, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		relative, relErr := filepath.Rel(baseResource, path)
		if relErr != nil || relative == "." {
			return nil
		}
		target := filepath.Join(targetResource, relative)
		if entry.IsDir() {
			_ = os.MkdirAll(target, 0o755)
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if _, statErr := os.Stat(target); statErr == nil {
			return nil
		}
		if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil {
			return nil
		}
		source, openErr := os.Open(path)
		if openErr != nil {
			return nil
		}
		output, createErr := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if createErr != nil {
			_ = source.Close()
			return nil
		}
		_, _ = io.Copy(output, source)
		_ = output.Close()
		_ = source.Close()
		return nil
	})
}
