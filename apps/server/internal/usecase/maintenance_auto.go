package usecase

import (
	"context"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

func (s *MaintenanceService) startAutoUpdateLoop() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx := s.serviceContext()
		ticker := time.NewTicker(s.updateInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.autoUpdateTick(ctx)
			}
		}
	}()
}

func (s *MaintenanceService) autoUpdateTick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	active := s.active != nil
	s.mu.Unlock()
	if active {
		return
	}
	if s.runs != nil {
		items, _, err := s.runs.ListRuns(ctx, RunListFilter{Active: true, Limit: 1})
		if err != nil || len(items) > 0 {
			return
		}
	}
	document, _, _, docErr := s.maintenanceDocument(ctx)
	if docErr != nil {
		return
	}
	auto, _ := document["autoUpdate"].(map[string]any)
	enabled, _ := auto["enabled"].(bool)
	if !enabled {
		return
	}
	updateCore, _ := auto["updateCore"].(bool)
	if updateCore {
		channel, _ := document["coreChannel"].(string)
		if channel == "" {
			channel = "stable"
		}
		if _, startErr := s.startJob("core", "auto", channel, "", "", CoreUpdateInput{Channel: channel}, nil); startErr != nil {
			s.recordAutoError(ctx, startErr.Detail)
		}
		return
	}
	updateResource, _ := auto["updateResource"].(bool)
	if !updateResource {
		return
	}
	source, _ := document["resourceSource"].(map[string]any)
	if s.resourceCheckFresh(source, clock.NowMillis(s.clock)) {
		if s.logger != nil {
			s.logger.Info("auto resource update skipped: MirrorChyan check interval not reached")
		}
		return
	}
	if _, startErr := s.startJob("resource", "auto", "", "", "", CoreUpdateInput{}, cloneNotificationMap(source)); startErr != nil {
		s.recordAutoError(ctx, startErr.Detail)
	}
}

func (s *MaintenanceService) recordAutoError(ctx context.Context, message string) {
	now := isoMillis(clock.NowMillis(s.clock))
	_ = s.mutateMaintenance(ctx, func(document map[string]any) {
		settings, _ := document["autoUpdate"].(map[string]any)
		if settings == nil {
			settings = map[string]any{
				"enabled": false, "updateCore": true, "updateResource": false, "warnOnFailure": false,
			}
			document["autoUpdate"] = settings
		}
		settings["lastError"] = message
		settings["lastErrorAt"] = now
	})
}
