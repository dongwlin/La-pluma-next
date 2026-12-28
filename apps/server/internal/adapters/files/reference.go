package files

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type ReferenceStore struct {
	dataDir      string
	resourceRoot string
	mu           sync.RWMutex
}

func NewReferenceStore(dataDir, resourceRoot string) *ReferenceStore {
	return &ReferenceStore{
		dataDir: strings.TrimSpace(dataDir), resourceRoot: strings.TrimSpace(resourceRoot),
	}
}

func (s *ReferenceStore) SetResourceRoot(root string) {
	s.mu.Lock()
	s.resourceRoot = strings.TrimSpace(root)
	s.mu.Unlock()
}

func (s *ReferenceStore) currentRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resourceRoot
}

func (s *ReferenceStore) resourceDirs() []string {
	root := s.currentRoot()
	if root == "" {
		return nil
	}
	dirs := []string{}
	if info, err := os.Stat(filepath.Join(root, "resource")); err == nil && info.IsDir() {
		dirs = append(dirs, filepath.Join(root, "resource"))
	}
	dirs = append(dirs, root)
	return dirs
}

func (s *ReferenceStore) readFirst(candidates []string) ([]byte, string, int64, bool, error) {
	for _, path := range candidates {
		if strings.TrimSpace(path) == "" {
			continue
		}
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", 0, false, err
		}
		if info.IsDir() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", 0, false, err
		}
		return data, path, info.ModTime().UnixMilli(), true, nil
	}
	return nil, "", 0, false, nil
}

func (s *ReferenceStore) resourceCandidates(rel ...string) []string {
	candidates := make([]string, 0)
	for _, dir := range s.resourceDirs() {
		for _, item := range rel {
			candidates = append(candidates, filepath.Join(dir, item))
		}
	}
	return candidates
}

func (s *ReferenceStore) dataCandidates(name string) []string {
	candidates := []string{}
	if s.dataDir != "" {
		candidates = append(candidates,
			filepath.Join(s.dataDir, name),
			filepath.Join(s.dataDir, "reference", name),
		)
	}
	for _, dir := range s.resourceDirs() {
		candidates = append(candidates, filepath.Join(dir, name))
	}
	return candidates
}

func (s *ReferenceStore) ItemCatalog(ctx context.Context) (map[string]usecase.GameDataItem, error) {
	_ = ctx
	result := map[string]usecase.GameDataItem{}
	indexData, _, _, foundIndex, err := s.readFirst(s.resourceCandidates("item_index.json"))
	if err != nil {
		return nil, err
	}
	if foundIndex {
		var document map[string]map[string]any
		if json.Unmarshal(indexData, &document) == nil {
			for id, raw := range document {
				if raw == nil {
					continue
				}
				item := result[id]
				item.ID = id
				if name, ok := raw["name"].(string); ok {
					item.Name = strings.TrimSpace(name)
				}
				if icon, ok := raw["icon"].(string); ok {
					item.Icon = strings.TrimSpace(icon)
				}
				if classify, ok := raw["classifyType"].(string); ok {
					item.ClassifyType = strings.TrimSpace(classify)
				}
				if sortID, ok := numberToInt(raw["sortId"]); ok {
					item.SortID = sortID
				}
				if item.Name != "" {
					result[id] = item
				}
			}
		}
	}
	tableData, _, _, foundTable, err := s.readFirst(s.resourceCandidates(
		filepath.Join("gamedata", "excel", "item_table.json"), "item_table.json",
	))
	if err != nil {
		return nil, err
	}
	if foundTable {
		var document struct {
			Items map[string]map[string]any `json:"items"`
		}
		if json.Unmarshal(tableData, &document) == nil {
			for id, raw := range document.Items {
				if raw == nil {
					continue
				}
				item := result[id]
				item.ID = id
				if name, ok := raw["name"].(string); ok && strings.TrimSpace(name) != "" {
					item.Name = strings.TrimSpace(name)
				}
				if iconID, ok := raw["iconId"].(string); ok {
					item.IconID = strings.TrimSpace(iconID)
				}
				if classify, ok := raw["classifyType"].(string); ok && item.ClassifyType == "" {
					item.ClassifyType = strings.TrimSpace(classify)
				}
				if sortID, ok := numberToInt(raw["sortId"]); ok && item.SortID == 0 {
					item.SortID = sortID
				}
				if rarity, ok := numberToInt(raw["rarity"]); ok {
					item.Rarity = rarity
				}
				if item.Icon == "" && item.IconID != "" {
					item.Icon = item.IconID + ".png"
				}
				if item.Name != "" {
					result[id] = item
				}
			}
		}
	}
	return result, nil
}

func (s *ReferenceStore) StageCatalog(ctx context.Context) ([]usecase.GameDataStage, error) {
	_ = ctx
	data, _, _, found, err := s.readFirst(s.resourceCandidates("stages.json"))
	if err != nil || !found {
		return []usecase.GameDataStage{}, err
	}
	var rawList []map[string]any
	if err := json.Unmarshal(data, &rawList); err != nil {
		return []usecase.GameDataStage{}, nil
	}
	stages := make([]usecase.GameDataStage, 0, len(rawList))
	for _, raw := range rawList {
		stageID, _ := raw["stageId"].(string)
		code, _ := raw["code"].(string)
		if strings.TrimSpace(stageID) == "" && strings.TrimSpace(code) == "" {
			continue
		}
		stage := usecase.GameDataStage{StageID: strings.TrimSpace(stageID), Code: strings.TrimSpace(code)}
		if apCost, ok := numberToInt(raw["apCost"]); ok {
			value := apCost
			stage.APCost = &value
		}
		stages = append(stages, stage)
	}
	return stages, nil
}

func (s *ReferenceStore) ActivityDocument(ctx context.Context) ([]byte, int64, bool, error) {
	_ = ctx
	candidates := []string{}
	candidates = append(candidates, s.resourceCandidates(
		filepath.Join("gui", "StageActivityV2.json"),
		filepath.Join("resource", "gui", "StageActivityV2.json"),
		"StageActivityV2.json",
	)...)
	if s.dataDir != "" {
		candidates = append(candidates,
			filepath.Join(s.dataDir, "StageActivityV2.json"),
			filepath.Join(s.dataDir, "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "reference", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "reference", "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "maa", "gui", "StageActivityV2.json"),
			filepath.Join(s.dataDir, "maa", "cache", "gui", "StageActivityV2.json"),
		)
	}
	data, _, updatedAt, found, err := s.readFirst(candidates)
	if err != nil || !found {
		return nil, 0, found, err
	}
	return data, updatedAt, true, nil
}

func (s *ReferenceStore) readReferenceJSON(ctx context.Context, name string) ([]byte, bool, error) {
	_ = ctx
	data, _, _, found, err := s.readFirst(s.dataCandidates(name))
	if err != nil || !found {
		return nil, found, err
	}
	return data, true, nil
}

func (s *ReferenceStore) OperatorMaterialsDocument(ctx context.Context) ([]byte, bool, error) {
	return s.readReferenceJSON(ctx, "operator-materials.json")
}

func (s *ReferenceStore) MaterialFormulasDocument(ctx context.Context) ([]byte, bool, error) {
	return s.readReferenceJSON(ctx, "material-formulas.json")
}

func (s *ReferenceStore) MaterialsDocument(ctx context.Context) ([]byte, bool, error) {
	return s.readReferenceJSON(ctx, "materials.json")
}

func (s *ReferenceStore) PenguinDropDataDocument(ctx context.Context) ([]byte, bool, error) {
	return s.readReferenceJSON(ctx, "penguin-drop-data.json")
}

func numberToInt(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		if typed != float64(int(typed)) {
			return 0, false
		}
		return int(typed), true
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case json.Number:
		n, err := typed.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}
