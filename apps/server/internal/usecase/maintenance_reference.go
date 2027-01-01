package usecase

import (
	"context"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const (
	ReferenceStatusReady      = "ready"
	ReferenceStatusStale      = "stale"
	ReferenceStatusMissing    = "missing"
	ReferenceStatusRefreshing = "refreshing"
)

type ReferenceGroupStatus struct {
	Status    string `json:"status"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

type ReferenceDataStatus struct {
	Status    string               `json:"status"`
	UpdatedAt string               `json:"updatedAt,omitempty"`
	LastError string               `json:"lastError,omitempty"`
	GameData  ReferenceGroupStatus `json:"gamedata"`
	Penguin   ReferenceGroupStatus `json:"penguin"`
}

type ReferenceDataPort interface {
	ReferenceStatus() ReferenceDataStatus
	RefreshReferenceData(ctx context.Context) ReferenceDataStatus
}

func (s *MaintenanceService) SetReferenceData(port ReferenceDataPort) {
	s.references = port
}

func (s *MaintenanceService) referenceDataStatus() ReferenceDataStatus {
	if s.references == nil {
		return missingReferenceDataStatus()
	}
	return s.references.ReferenceStatus()
}

func missingReferenceDataStatus() ReferenceDataStatus {
	missing := ReferenceGroupStatus{Status: ReferenceStatusMissing}
	return ReferenceDataStatus{
		Status:   ReferenceStatusMissing,
		GameData: missing,
		Penguin:  missing,
	}
}

func (s *MaintenanceService) RefreshReferenceData(ctx context.Context) (ReferenceDataStatus, *fault.Error) {
	if s.references == nil {
		return ReferenceDataStatus{}, fault.Internal("参考数据刷新不可用")
	}
	return s.references.RefreshReferenceData(ctx), nil
}
