package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func readResourceVersion(root string) (string, error) {
	return readResourceVersionFile(filepath.Join(root, "resource", "version.json"))
}

func readResourceVersionFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("资源缺少 version.json")
	}
	var document struct {
		LastUpdated string `json:"last_updated"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return "", errors.New("资源 version.json 格式无效")
	}
	version := strings.TrimSpace(document.LastUpdated)
	if version == "" {
		return "", errors.New("资源 version.json 缺少 last_updated")
	}
	return version, nil
}

func readJSONMap(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	return document, nil
}

func nonEmptyObject(path string) bool {
	document, err := readJSONMap(path)
	return err == nil && len(document) > 0
}

func validateTaskFile(path string) bool {
	document, err := readJSONMap(path)
	if err != nil || len(document) == 0 {
		return false
	}
	for _, value := range document {
		if _, ok := value.(map[string]any); !ok {
			return false
		}
	}
	return true
}

func validateTaskTree(ctx context.Context, directory string) (int, bool) {
	count := 0
	valid := true
	_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			valid = false
			return fs.SkipDir
		}
		if ctx.Err() != nil {
			valid = false
			return filepath.SkipAll
		}
		if entry.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			if !validateTaskFile(path) {
				valid = false
			}
			count++
		}
		return nil
	})
	if !valid {
		return count, false
	}
	return count, true
}

func hasTemplatePNG(ctx context.Context, directory string) bool {
	found := false
	_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if entry.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			if info, statErr := entry.Info(); statErr == nil && info.Size() > 0 {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}

func validateResourceStages(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil || len(items) == 0 {
		return false
	}
	return true
}

func validateResourceRoot(ctx context.Context, stagedDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	resourceDir := filepath.Join(stagedDir, "resource")
	if _, err := readResourceVersion(stagedDir); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tasksPath := filepath.Join(resourceDir, "tasks.json")
	if info, err := os.Stat(tasksPath); err == nil && !info.IsDir() {
		if !validateTaskFile(tasksPath) {
			return errors.New("资源 tasks.json 无效")
		}
	} else {
		count, ok := validateTaskTree(ctx, filepath.Join(resourceDir, "tasks"))
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ok || count == 0 {
			return errors.New("资源 tasks 目录无效")
		}
	}
	if !hasTemplatePNG(ctx, filepath.Join(resourceDir, "template")) {
		if err := ctx.Err(); err != nil {
			return err
		}
		return errors.New("资源 template 目录缺少有效 PNG")
	}
	if !validateResourceStages(filepath.Join(resourceDir, "stages.json")) {
		return errors.New("资源 stages.json 无效")
	}
	for _, name := range []string{"battle_data.json", "infrast.json", "recruitment.json", "item_index.json"} {
		if !nonEmptyObject(filepath.Join(resourceDir, name)) {
			return errors.New("资源关键数据文件无效")
		}
	}
	return nil
}

func treeSHA(ctx context.Context, root string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	paths := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("资源目录包含符号链接")
		}
		if entry.Type().IsRegular() {
			relative, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			paths = append(paths, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	hasher := sha256.New()
	for _, relative := range paths {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		info, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(relative)))
		if statErr != nil {
			return "", statErr
		}
		_, _ = hasher.Write([]byte(relative))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(strconv.FormatInt(info.Size(), 10)))
		_, _ = hasher.Write([]byte{0})
		file, openErr := os.Open(filepath.Join(root, filepath.FromSlash(relative)))
		if openErr != nil {
			return "", openErr
		}
		_, copyErr := io.Copy(hasher, contextReader{ctx: ctx, reader: file})
		_ = file.Close()
		if copyErr != nil {
			return "", copyErr
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func copyResourceTree(ctx context.Context, source, targetResourceDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(targetResourceDir, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			relative, relErr := filepath.Rel(source, path)
			if relErr != nil {
				return relErr
			}
			if relative == "." {
				return nil
			}
			return os.MkdirAll(filepath.Join(targetResourceDir, relative), 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("资源目录包含符号链接")
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, relErr := filepath.Rel(source, path)
		if relErr != nil {
			return relErr
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(targetResourceDir, relative)), 0o755); err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(filepath.Join(targetResourceDir, relative), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, contextReader{ctx: ctx, reader: input})
		closeErr := output.Close()
		_ = input.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func createResourceStaging(parent string) (string, error) {
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", errors.New("创建资源临时目录失败")
	}
	staged, err := os.MkdirTemp(parent, ".resource-staging-*")
	if err != nil {
		return "", errors.New("创建资源临时目录失败")
	}
	if err := os.MkdirAll(filepath.Join(staged, "resource"), 0o755); err != nil {
		_ = os.RemoveAll(staged)
		return "", errors.New("创建资源临时目录失败")
	}
	return staged, nil
}

func findResourceSourceDir(root string) (string, error) {
	if info, err := os.Stat(filepath.Join(root, "resource", "version.json")); err == nil && !info.IsDir() {
		return filepath.Join(root, "resource"), nil
	}
	if info, err := os.Stat(filepath.Join(root, "version.json")); err == nil && !info.IsDir() {
		return root, nil
	}
	return "", errors.New("资源源缺少 resource 目录或 version.json")
}

func prepareFromDirectory(ctx context.Context, sourceDir, stagingParent string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", errors.New("资源同步已取消")
	}
	resourceSource, err := findResourceSourceDir(sourceDir)
	if err != nil {
		return "", "", err
	}
	stagedDir, err := createResourceStaging(stagingParent)
	if err != nil {
		return "", "", err
	}
	if copyErr := copyResourceTree(ctx, resourceSource, filepath.Join(stagedDir, "resource")); copyErr != nil {
		_ = os.RemoveAll(stagedDir)
		if ctx.Err() != nil {
			return "", "", errors.New("资源同步已取消")
		}
		return "", "", copyErr
	}
	if validateErr := validateResourceRoot(ctx, stagedDir); validateErr != nil {
		_ = os.RemoveAll(stagedDir)
		if ctx.Err() != nil {
			return "", "", errors.New("资源同步已取消")
		}
		return "", "", validateErr
	}
	sha, shaErr := treeSHA(ctx, stagedDir)
	if shaErr != nil {
		_ = os.RemoveAll(stagedDir)
		if ctx.Err() != nil {
			return "", "", errors.New("资源同步已取消")
		}
		return "", "", shaErr
	}
	return stagedDir, sha, nil
}
