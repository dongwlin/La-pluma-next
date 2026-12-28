package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const resourceManifestFile = "resource-manifest.json"

type ResourceVersionManifest struct {
	BaseCoreVersion string `json:"baseCoreVersion"`
	BaseCorePath    string `json:"baseCorePath"`
	SourceVersion   string `json:"sourceVersion"`
	SourceSHA256    string `json:"sourceSha256"`
}

type mergeContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r mergeContextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}

func MergeResourceBase(ctx context.Context, stagedDir string, requireBase, baseFirst bool, baseRoots ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(stagedDir) == "" {
		return errors.New("resource staging directory is required")
	}
	targetResource := filepath.Join(stagedDir, "resource")
	if info, err := os.Stat(targetResource); err != nil || !info.IsDir() {
		return errors.New("resource staging directory has no resource root")
	}
	seen := map[string]bool{}
	baseFound := false
	overwrite := baseFirst
	for _, root := range baseRoots {
		cleaned := filepath.Clean(strings.TrimSpace(root))
		if cleaned == "" || cleaned == "." || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		if cleaned == filepath.Clean(stagedDir) {
			continue
		}
		_, found, err := mergeResourceTree(ctx, cleaned, stagedDir, overwrite)
		if err != nil {
			return fmt.Errorf("merge resource base %q: %w", cleaned, err)
		}
		if found {
			baseFound = true
			overwrite = false
		}
	}
	if requireBase && !baseFound {
		return errors.New("no base resource directory was merged")
	}
	return nil
}

func mergeResourceTree(ctx context.Context, baseRoot, stagedDir string, overwrite bool) (int, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	baseResource := filepath.Join(baseRoot, "resource")
	info, err := os.Stat(baseResource)
	if err != nil || !info.IsDir() {
		return 0, false, nil
	}
	targetResource := filepath.Join(stagedDir, "resource")
	copied := 0
	walkErr := filepath.WalkDir(baseResource, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		relative, relErr := filepath.Rel(baseResource, path)
		if relErr != nil || relative == "." {
			return nil
		}
		target := filepath.Join(targetResource, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if _, statErr := os.Stat(target); statErr == nil {
			if !overwrite {
				return nil
			}
			if removeErr := os.RemoveAll(target); removeErr != nil {
				return removeErr
			}
		}
		if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil {
			return mkErr
		}
		temp, tempErr := os.CreateTemp(filepath.Dir(target), ".resource-merge-*")
		if tempErr != nil {
			return tempErr
		}
		tempPath := temp.Name()
		removeTemp := true
		defer func() {
			if removeTemp {
				_ = os.Remove(tempPath)
			}
		}()
		source, openErr := os.Open(path)
		if openErr != nil {
			_ = temp.Close()
			return openErr
		}
		_, copyErr := io.Copy(temp, mergeContextReader{ctx: ctx, reader: source})
		closeSourceErr := source.Close()
		chmodErr := temp.Chmod(0o644)
		closeTempErr := temp.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeSourceErr != nil {
			return closeSourceErr
		}
		if chmodErr != nil {
			return chmodErr
		}
		if closeTempErr != nil {
			return closeTempErr
		}
		if renameErr := os.Rename(tempPath, target); renameErr != nil {
			return renameErr
		}
		removeTemp = false
		copied++
		return nil
	})
	return copied, true, walkErr
}

func writeResourceManifest(dir string, manifest ResourceVersionManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, resourceManifestFile), append(data, '\n'), 0o644)
}

func readResourceManifest(dir string) (ResourceVersionManifest, bool) {
	data, err := os.ReadFile(filepath.Join(dir, resourceManifestFile))
	if err != nil {
		return ResourceVersionManifest{}, false
	}
	var manifest ResourceVersionManifest
	if json.Unmarshal(data, &manifest) != nil {
		return ResourceVersionManifest{}, false
	}
	return manifest, true
}
