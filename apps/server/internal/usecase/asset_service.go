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

func (s *AssetService) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = false
	s.entries = nil
	s.byID = map[string]operator.Entry{}
}

func (s *AssetService) loadEntries(ctx context.Context) ([]operator.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.entries, true
	}
	if s.source == nil {
		return nil, false
	}
	loaded, err := s.source.LoadOperators(ctx)
	if err != nil || len(loaded) == 0 {
		return nil, false
	}
	entries := append([]operator.Entry(nil), loaded...)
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
	return entries, true
}

func (s *AssetService) ListOperators(ctx context.Context) []OperatorView {
	entries, available := s.loadEntries(ctx)
	if !available {
		return []OperatorView{}
	}
	views := make([]OperatorView, 0, len(entries))
	for _, entry := range entries {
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
	entries, available := s.loadEntries(ctx)
	if !available {
		return true
	}
	for _, entry := range entries {
		if entry.ID == id {
			return true
		}
	}
	return false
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
