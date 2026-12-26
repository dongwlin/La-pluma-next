package usecase

import (
	"context"
	"net/url"
	"sort"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/operator"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type AssetSource interface {
	LoadOperators(ctx context.Context) ([]operator.Entry, error)
	ReadGameAsset(ctx context.Context, kind, fileName string) ([]byte, string, bool, error)
}

type OperatorView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Rarity     int    `json:"rarity,omitempty"`
	Profession string `json:"profession,omitempty"`
	Position   string `json:"position,omitempty"`
	Quote      string `json:"quote"`
	AvatarURL  string `json:"avatarUrl"`
}

type AssetService struct {
	source  AssetSource
	mu      sync.Mutex
	loaded  bool
	entries []operator.Entry
	byID    map[string]operator.Entry
}

func NewAssetService(source AssetSource) *AssetService {
	return &AssetService{source: source, byID: map[string]operator.Entry{}}
}

func (s *AssetService) ensureLoaded(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return
	}
	var entries []operator.Entry
	if s.source != nil {
		loaded, err := s.source.LoadOperators(ctx)
		if err == nil && len(loaded) > 0 {
			entries = loaded
		}
	}
	if len(entries) == 0 {
		entries = operator.BuiltinEntries()
	}
	hasDefault := false
	for _, entry := range entries {
		if entry.ID == operator.DefaultID {
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		entries = append(entries, operator.Entry{ID: operator.DefaultID, Name: operator.DefaultName})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Rarity != entries[j].Rarity {
			return entries[i].Rarity > entries[j].Rarity
		}
		if entries[i].Name != entries[j].Name {
			return entries[i].Name < entries[j].Name
		}
		return entries[i].ID < entries[j].ID
	})
	s.entries = entries
	s.byID = make(map[string]operator.Entry, len(entries))
	for _, entry := range entries {
		s.byID[entry.ID] = entry
	}
	s.loaded = true
}

func (s *AssetService) ListOperators(ctx context.Context) []OperatorView {
	s.ensureLoaded(ctx)
	views := make([]OperatorView, 0, len(s.entries))
	for _, entry := range s.entries {
		views = append(views, OperatorView{
			ID: entry.ID, Name: entry.Name, Rarity: entry.Rarity,
			Profession: entry.Profession, Position: entry.Position,
			Quote:     operator.QuoteFor(entry),
			AvatarURL: "/game-assets/avatar/" + url.PathEscape(operator.CanonicalID(entry.ID)) + ".png",
		})
	}
	return views
}

func (s *AssetService) HasOperator(ctx context.Context, id string) bool {
	s.ensureLoaded(ctx)
	_, ok := s.byID[id]
	return ok
}

func (s *AssetService) ReadGameAsset(ctx context.Context, kind, fileName string) ([]byte, string, bool, *fault.Error) {
	if s.source == nil {
		return nil, "", false, nil
	}
	data, contentType, found, err := s.source.ReadGameAsset(ctx, kind, fileName)
	if err != nil {
		return nil, "", false, fault.Internal("读取游戏资源失败")
	}
	return data, contentType, found, nil
}
