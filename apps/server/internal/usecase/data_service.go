package usecase

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

type GameDataItem struct {
	ID           string
	Name         string
	Icon         string
	IconID       string
	ClassifyType string
	SortID       int
	Rarity       int
}

type GameDataStage struct {
	StageID string
	Code    string
	APCost  *int
}

type ActivityDocumentResult struct {
	Data           []byte
	UpdatedAt      int64
	Source         string
	Stale          bool
	FailureMessage string
}

type GameDataCatalog interface {
	ItemCatalog(ctx context.Context) (map[string]GameDataItem, error)
	StageCatalog(ctx context.Context) ([]GameDataStage, error)
	ActivityDocument(ctx context.Context) (ActivityDocumentResult, error)
}

type DataService struct {
	drops       DropRepository
	snapshots   RecognitionRepository
	profiles    ProfileRepository
	catalog     GameDataCatalog
	clock       clock.Clock
	defaultType string
}

func NewDataService(drops DropRepository, snapshots RecognitionRepository, profiles ProfileRepository, catalog GameDataCatalog, c clock.Clock, defaultType string) *DataService {
	return &DataService{
		drops: drops, snapshots: snapshots, profiles: profiles, catalog: catalog,
		clock: c, defaultType: defaultType,
	}
}
