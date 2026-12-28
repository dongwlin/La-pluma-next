package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type CopilotFileStore struct {
	dataDir string
}

func NewCopilotFileStore(dataDir string) *CopilotFileStore {
	return &CopilotFileStore{dataDir: strings.TrimSpace(dataDir)}
}

func (s *CopilotFileStore) SaveCopilotFile(ctx context.Context, name, content string) (usecase.CopilotSavedFile, error) {
	_ = ctx
	if s.dataDir == "" {
		return usecase.CopilotSavedFile{}, errors.New("data directory is unavailable")
	}
	dir := filepath.Join(s.dataDir, "copilot-imports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return usecase.CopilotSavedFile{}, err
	}
	fileID := id.NewV4()
	path := filepath.Join(dir, fileID+".json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return usecase.CopilotSavedFile{}, err
	}
	return usecase.CopilotSavedFile{
		ID: fileID, Name: name, Path: path, Bytes: len(content),
	}, nil
}

var _ usecase.CopilotFileWriter = (*CopilotFileStore)(nil)
