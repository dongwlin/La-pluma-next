package files

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var safeAssetKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type itemIconAliasTable struct {
	byIconID      map[string][]string
	byLowerIconID map[string][]string
	byItemID      map[string]string
}

func emptyItemIconAliasTable() itemIconAliasTable {
	return itemIconAliasTable{
		byIconID:      map[string][]string{},
		byLowerIconID: map[string][]string{},
		byItemID:      map[string]string{},
	}
}

func (t itemIconAliasTable) hasAliases() bool {
	return len(t.byItemID) > 0
}

func appendAliasCandidate(table map[string][]string, key, itemID string) {
	candidates := table[key]
	for _, existing := range candidates {
		if existing == itemID {
			return
		}
	}
	table[key] = append(candidates, itemID)
}

func parseItemTableAliases(data []byte) itemIconAliasTable {
	table := emptyItemIconAliasTable()
	var document struct {
		Items map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(data, &document); err != nil || document.Items == nil {
		return table
	}
	itemIDs := make([]string, 0, len(document.Items))
	for itemID := range document.Items {
		itemIDs = append(itemIDs, itemID)
	}
	sort.Strings(itemIDs)
	for _, itemID := range itemIDs {
		if !safeAssetKeyPattern.MatchString(itemID) {
			continue
		}
		var entry struct {
			IconID string `json:"iconId"`
		}
		if err := json.Unmarshal(document.Items[itemID], &entry); err != nil {
			continue
		}
		iconID := entry.IconID
		if !safeAssetKeyPattern.MatchString(iconID) {
			continue
		}
		appendAliasCandidate(table.byIconID, iconID, itemID)
		appendAliasCandidate(table.byLowerIconID, strings.ToLower(iconID), itemID)
		if _, exists := table.byItemID[itemID]; !exists {
			table.byItemID[itemID] = iconID
		}
	}
	return table
}

func iconIDFromFileName(value string) string {
	base := value
	if index := strings.LastIndexAny(base, `/\`); index >= 0 {
		base = base[index+1:]
	}
	if strings.HasSuffix(strings.ToLower(base), ".png") {
		base = base[:len(base)-4]
	}
	if !safeAssetKeyPattern.MatchString(base) {
		return ""
	}
	return base
}

func parseItemIndexAliases(data []byte) itemIconAliasTable {
	table := emptyItemIconAliasTable()
	var document map[string]json.RawMessage
	if err := json.Unmarshal(data, &document); err != nil || document == nil {
		return table
	}
	itemIDs := make([]string, 0, len(document))
	for itemID := range document {
		itemIDs = append(itemIDs, itemID)
	}
	sort.Strings(itemIDs)
	for _, itemID := range itemIDs {
		if !safeAssetKeyPattern.MatchString(itemID) {
			continue
		}
		var entry struct {
			Icon string `json:"icon"`
		}
		if err := json.Unmarshal(document[itemID], &entry); err != nil {
			continue
		}
		iconID := iconIDFromFileName(entry.Icon)
		if iconID == "" {
			continue
		}
		appendAliasCandidate(table.byIconID, iconID, itemID)
		appendAliasCandidate(table.byLowerIconID, strings.ToLower(iconID), itemID)
		if _, exists := table.byItemID[itemID]; !exists {
			table.byItemID[itemID] = iconID
		}
	}
	return table
}

func (s *AssetStore) aliasMetadataPaths(root string) ([]string, []string) {
	itemTablePaths := make([]string, 0, 4)
	itemIndexPaths := make([]string, 0, 3)
	if root != "" {
		itemTablePaths = append(itemTablePaths,
			filepath.Join(root, "resource", "gamedata", "excel", "item_table.json"),
			filepath.Join(root, "gamedata", "excel", "item_table.json"),
		)
		itemIndexPaths = append(itemIndexPaths,
			filepath.Join(root, "resource", "item_index.json"),
			filepath.Join(root, "item_index.json"),
		)
	}
	if s.gameAssetDir != "" {
		itemTablePaths = append(itemTablePaths,
			filepath.Join(s.gameAssetDir, "gamedata", "excel", "item_table.json"),
			filepath.Join(s.gameAssetDir, "item_table.json"),
		)
		itemIndexPaths = append(itemIndexPaths, filepath.Join(s.gameAssetDir, "item_index.json"))
	}
	return itemTablePaths, itemIndexPaths
}

func aliasFilesSignature(itemTablePaths, itemIndexPaths []string) string {
	var builder strings.Builder
	appendGroup := func(paths []string) {
		for _, path := range paths {
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				fmt.Fprintf(&builder, "%s:-;", path)
				continue
			}
			fmt.Fprintf(&builder, "%s:%d:%d;", path, info.ModTime().UnixNano(), info.Size())
		}
		builder.WriteByte('|')
	}
	appendGroup(itemTablePaths)
	appendGroup(itemIndexPaths)
	return builder.String()
}

func readAliasTableFromPaths(itemTablePaths, itemIndexPaths []string) itemIconAliasTable {
	for _, path := range itemTablePaths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		table := parseItemTableAliases(data)
		if table.hasAliases() {
			return table
		}
	}
	for _, path := range itemIndexPaths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		table := parseItemIndexAliases(data)
		if table.hasAliases() {
			return table
		}
	}
	return emptyItemIconAliasTable()
}

func (s *AssetStore) loadItemIconAliasTable(root string) itemIconAliasTable {
	itemTablePaths, itemIndexPaths := s.aliasMetadataPaths(root)
	cacheKey := root + "\x00" + s.gameAssetDir
	signature := aliasFilesSignature(itemTablePaths, itemIndexPaths)

	s.aliasMu.Lock()
	if s.aliasCacheKey == cacheKey && s.aliasCacheSig == signature {
		table := s.aliasCacheTable
		s.aliasMu.Unlock()
		return table
	}
	s.aliasMu.Unlock()

	table := readAliasTableFromPaths(itemTablePaths, itemIndexPaths)

	s.aliasMu.Lock()
	s.aliasCacheKey = cacheKey
	s.aliasCacheSig = signature
	s.aliasCacheTable = table
	s.aliasMu.Unlock()
	return table
}

func (s *AssetStore) itemAliasCandidates(root, requestKey string) []string {
	table := s.loadItemIconAliasTable(root)
	if !table.hasAliases() {
		return nil
	}
	candidates := make([]string, 0, 4)
	seen := map[string]struct{}{}
	add := func(key string) {
		if key == "" || key == requestKey || !safeAssetKeyPattern.MatchString(key) {
			return
		}
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, key)
	}
	itemIDs := table.byIconID[requestKey]
	if len(itemIDs) == 0 {
		itemIDs = table.byLowerIconID[strings.ToLower(requestKey)]
	}
	for _, itemID := range itemIDs {
		add(itemID)
	}
	if iconID, ok := table.byItemID[requestKey]; ok {
		add(iconID)
	}
	return candidates
}
