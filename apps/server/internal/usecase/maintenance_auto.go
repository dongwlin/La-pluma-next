package usecase

import (
	"context"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

const autoUpdatePollInterval = 30 * time.Second

func (s *MaintenanceService) startAutoUpdateLoop() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx := s.serviceContext()
		ticker := time.NewTicker(autoUpdatePollInterval)
		defer ticker.Stop()
		var (
			armed    bool
			interval time.Duration
			nextDue  time.Time
		)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				now := s.clock.Now()
				document, _, _, docErr := s.maintenanceDocument(ctx)
				if docErr != nil {
					continue
				}
				auto, _ := document["autoUpdate"].(map[string]any)
				enabled, _ := auto["enabled"].(bool)
				if !enabled {
					armed = false
					interval = 0
					continue
				}
				configured := configuredAutoUpdateInterval(auto)
				if !armed || interval != configured {
					armed = true
					interval = configured
					nextDue = now.Add(configured)
				}
				if now.Before(nextDue) {
					continue
				}
				if !s.autoUpdateBusy(ctx) {
					s.autoUpdateTick(ctx)
				}
				for !nextDue.After(now) {
					nextDue = nextDue.Add(configured)
				}
			}
		}
	}()
}

func configuredAutoUpdateInterval(auto map[string]any) time.Duration {
	minutes := int64(defaultAutoUpdateIntervalMinutes)
	if auto != nil {
		if value, ok := jsonInt(auto["intervalMinutes"]); ok && value >= minAutoUpdateIntervalMinutes && value <= maxAutoUpdateIntervalMinutes {
			minutes = value
		}
	}
	return time.Duration(minutes) * time.Minute
}

func (s *MaintenanceService) autoUpdateBusy(ctx context.Context) bool {
	s.mu.Lock()
	active := s.active != nil
	s.mu.Unlock()
	if active {
		return true
	}
	if s.runs != nil {
		items, _, err := s.runs.ListRuns(ctx, RunListFilter{Active: true, Limit: 1})
		if err != nil || len(items) > 0 {
			return true
		}
	}
	return false
}

func (s *MaintenanceService) autoUpdateTick(ctx context.Context) {
	if ctx.Err() != nil {
		return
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
				"intervalMinutes": defaultAutoUpdateIntervalMinutes,
			}
			document["autoUpdate"] = settings
		}
		settings["lastError"] = message
		settings["lastErrorAt"] = now
	})
}
