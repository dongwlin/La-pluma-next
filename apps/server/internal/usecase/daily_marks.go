package usecase

import (
	"strings"
	"time"
)

const dailyMarkRetentionDays = 35

func pruneProfileMarks(profileMarks map[string]any, currentDay string) {
	dayDate, err := time.Parse("2006-01-02", currentDay)
	if err != nil {
		return
	}
	cutoffDate := dayDate.AddDate(0, 0, -(dailyMarkRetentionDays - 1))
	cutoffDay := cutoffDate.Format("2006-01-02")
	cutoffYear, cutoffWeek := cutoffDate.ISOWeek()
	cutoffWeekToken := formatYearWeek(cutoffYear, cutoffWeek)
	for _, rawTask := range profileMarks {
		taskMarks, ok := rawTask.(map[string]any)
		if !ok {
			continue
		}
		for token := range taskMarks {
			if isDateToken(token) {
				if token < cutoffDay {
					delete(taskMarks, token)
				}
				continue
			}
			if strings.Contains(token, "-W") {
				if token < cutoffWeekToken {
					delete(taskMarks, token)
				}
			}
		}
	}
}

func isDateToken(token string) bool {
	if len(token) != 10 || token[4] != '-' || token[7] != '-' {
		return false
	}
	_, err := time.Parse("2006-01-02", token)
	return err == nil
}
