package usecase

import (
	"context"
	"strings"
)

func (s *RunService) profileScheduleClientType(ctx context.Context, snapshot RunInputSnapshot, profileID string) string {
	conn, _ := s.rawConnectionFor(ctx, snapshot, profileID)
	if value := strings.TrimSpace(conn.ClientType); value != "" {
		return value
	}
	if value := strings.TrimSpace(snapshot.TimezoneClientType); value != "" {
		return value
	}
	if value := strings.TrimSpace(s.defaults.ClientType); value != "" {
		return value
	}
	return "Official"
}
