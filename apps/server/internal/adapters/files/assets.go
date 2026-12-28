package files

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/operator"
)

type AssetStore struct {
	resourceRoot string
	gameAssetDir string
	mu           sync.RWMutex

	aliasMu         sync.Mutex
	aliasCacheKey   string
	aliasCacheSig   string
	aliasCacheTable itemIconAliasTable
}

func NewAssetStore(resourceRoot, gameAssetDir string) *AssetStore {
	return &AssetStore{resourceRoot: strings.TrimSpace(resourceRoot), gameAssetDir: strings.TrimSpace(gameAssetDir)}
}

func (s *AssetStore) SetResourceRoot(root string) {
	s.mu.Lock()
	s.resourceRoot = strings.TrimSpace(root)
	s.mu.Unlock()
}

func (s *AssetStore) currentRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resourceRoot
}

type battleDataCharacter struct {
	Name       string  `json:"name"`
	Rarity     float64 `json:"rarity"`
	Profession string  `json:"profession"`
	Position   string  `json:"position"`
}

func (s *AssetStore) LoadOperators(ctx context.Context) ([]operator.Entry, error) {
	_ = ctx
	root := s.currentRoot()
	paths := []string{}
	if root != "" {
		paths = append(paths, filepath.Join(root, "resource", "battle_data.json"), filepath.Join(root, "battle_data.json"))
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var document struct {
			Chars map[string]battleDataCharacter `json:"chars"`
		}
		if err := json.Unmarshal(data, &document); err != nil {
			return nil, err
		}
		entries := make([]operator.Entry, 0, len(document.Chars))
		for id, char := range document.Chars {
			if !operator.IsPlayableID(id) || strings.TrimSpace(char.Name) == "" {
				continue
			}
			entries = append(entries, operator.Entry{
				ID: id, Name: strings.TrimSpace(char.Name), Rarity: int(char.Rarity),
				Profession: strings.TrimSpace(char.Profession), Position: strings.TrimSpace(char.Position),
			})
		}
		if len(entries) == 0 {
			return nil, errors.New("battle_data.json has no playable operators")
		}
		return entries, nil
	}
	return nil, os.ErrNotExist
}

func (s *AssetStore) ReadGameAsset(ctx context.Context, kind, fileName string) ([]byte, string, bool, error) {
	_ = ctx
	if kind != "item" && kind != "avatar" {
		return nil, "", false, nil
	}
	if !safeAssetFileName(fileName) {
		return nil, "", false, nil
	}
	contentType := assetContentType(fileName)
	if contentType == "" {
		return nil, "", false, nil
	}
	for _, candidateName := range s.avatarCandidateNames(kind, fileName) {
		if !safeAssetFileName(candidateName) {
			continue
		}
		data, found, err := s.readAssetByName(kind, candidateName)
		if err != nil {
			return nil, "", false, err
		}
		if found {
			return data, contentType, true, nil
		}
	}
	if kind == "item" {
		extension := filepath.Ext(fileName)
		stem := strings.TrimSuffix(fileName, extension)
		for _, aliasKey := range s.itemAliasCandidates(s.currentRoot(), stem) {
			candidateName := aliasKey + extension
			if !safeAssetFileName(candidateName) {
				continue
			}
			data, found, err := s.readAssetByName(kind, candidateName)
			if err != nil {
				return nil, "", false, err
			}
			if found {
				return data, contentType, true, nil
			}
		}
	}
	return nil, "", false, nil
}

func (s *AssetStore) avatarCandidateNames(kind, fileName string) []string {
	if kind != "avatar" {
		return []string{fileName}
	}
	extension := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, extension)
	names := []string{fileName}
	add := func(name string) {
		for _, existing := range names {
			if existing == name {
				return
			}
		}
		names = append(names, name)
	}
	base := stem
	variantSuffix := ""
	if strings.HasSuffix(stem, "_1") || strings.HasSuffix(stem, "_2") {
		variantSuffix = stem[len(stem)-2:]
		base = stem[:len(stem)-2]
	}
	if canonical := operator.CanonicalID(base); canonical != base {
		if variantSuffix != "" {
			add(canonical + variantSuffix + extension)
		}
		add(canonical + extension)
	} else if variantSuffix != "" {
		add(base + extension)
	}
	return names
}

func (s *AssetStore) readAssetByName(kind, fileName string) ([]byte, bool, error) {
	for _, dir := range s.assetDirs(kind) {
		data, found, err := readAssetFromDir(dir, fileName)
		if err != nil {
			return nil, false, err
		}
		if found {
			return data, true, nil
		}
	}
	return nil, false, nil
}

func (s *AssetStore) assetDirs(kind string) []string {
	if s.gameAssetDir != "" {
		return []string{filepath.Join(s.gameAssetDir, kind)}
	}
	root := s.currentRoot()
	if root == "" {
		return nil
	}
	sub := kind
	if kind == "item" {
		sub = "items"
	}
	return []string{
		filepath.Join(root, "resource", "template", sub),
		filepath.Join(root, "template", sub),
	}
}

func safeAssetFileName(name string) bool {
	if name == "" || len(name) > 200 || strings.HasPrefix(name, ".") {
		return false
	}
	for _, ch := range name {
		if ch == '/' || ch == '\\' || ch < 0x20 || ch == 0x7f {
			return false
		}
	}
	return filepath.Base(name) == name
}

func assetContentType(fileName string) string {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return ""
	}
}

func readAssetFromDir(dir, fileName string) ([]byte, bool, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, false, nil
	}
	rootAbs, err := filepath.Abs(dir)
	if err != nil {
		return nil, false, err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return nil, false, nil
	}
	candidate, err := filepath.EvalSymlinks(filepath.Join(rootAbs, fileName))
	if err != nil {
		return nil, false, nil
	}
	relative, err := filepath.Rel(rootReal, candidate)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, false, nil
	}
	info, err := os.Stat(candidate)
	if err != nil || info.IsDir() {
		return nil, false, nil
	}
	data, err := os.ReadFile(candidate)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}
