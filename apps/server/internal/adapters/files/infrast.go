package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const maxInfrastScheduleBytes = 2 << 20

type InfrastFileStore struct {
	configDir string
}

func NewInfrastFileStore(configDir string) *InfrastFileStore {
	return &InfrastFileStore{configDir: strings.TrimSpace(configDir)}
}

func (s *InfrastFileStore) root() string {
	if s.configDir == "" {
		return ""
	}
	return filepath.Join(s.configDir, "infrast")
}

func (s *InfrastFileStore) resolve(name string) (string, error) {
	root := s.root()
	if root == "" {
		return "", errors.New("maa config directory is unavailable")
	}
	if filepath.Base(name) != name || name == "." || name == ".." {
		return "", errors.New("invalid schedule name")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(rootReal, name)
	if info, err := os.Lstat(candidate); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", errors.New("schedule file is not a regular file")
		}
	}
	parentReal, err := filepath.EvalSymlinks(filepath.Dir(candidate))
	if err != nil {
		return "", err
	}
	if parentReal != rootReal {
		return "", errors.New("schedule path escapes directory")
	}
	return candidate, nil
}

func (s *InfrastFileStore) ListInfrastFiles(ctx context.Context) ([]usecase.InfrastScheduleFile, error) {
	_ = ctx
	root := s.root()
	if root == "" {
		return []usecase.InfrastScheduleFile{}, nil
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return []usecase.InfrastScheduleFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := make([]usecase.InfrastScheduleFile, 0)
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxInfrastScheduleBytes {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			continue
		}
		files = append(files, usecase.InfrastScheduleFile{
			Name: entry.Name(), Data: data, UpdatedAtMs: info.ModTime().UnixMilli(),
		})
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func (s *InfrastFileStore) ReadInfrastFile(ctx context.Context, name string) ([]byte, int64, error) {
	_ = ctx
	path, err := s.resolve(name)
	if err != nil {
		return nil, 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxInfrastScheduleBytes {
		return nil, 0, errors.New("schedule file is invalid")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	return data, info.ModTime().UnixMilli(), nil
}

func (s *InfrastFileStore) WriteInfrastFile(ctx context.Context, name string, data []byte) error {
	_ = ctx
	path, err := s.resolve(name)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".infrast-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()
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
	return os.Rename(tempPath, path)
}

var _ usecase.InfrastFileStore = (*InfrastFileStore)(nil)
