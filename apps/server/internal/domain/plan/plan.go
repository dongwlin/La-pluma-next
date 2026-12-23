package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type Schedule struct {
	Enabled        bool     `json:"enabled"`
	Times          []string `json:"times"`
	PausedTimes    []string `json:"pausedTimes"`
	RegisteredAtMs *int64   `json:"registeredAtMs,omitempty"`
	LastError      *string  `json:"lastError,omitempty"`
}

type Plan struct {
	ID                string
	Name              string
	ProfileIDs        []string
	FailurePolicy     string
	TimezoneProfileID *string
	Schedule          Schedule
	CreatedAtMs       int64
	UpdatedAtMs       int64
	Revision          string
}

var scheduleTimePattern = regexp.MustCompile(`^(?:[01]\d|2[0-3]):[0-5]\d$`)

func normalizeTimes(value []string) []string {
	out := make([]string, 0, len(value))
	seen := map[string]struct{}{}
	for _, raw := range value {
		t := strings.TrimSpace(raw)
		if !scheduleTimePattern.MatchString(t) {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func NormalizeSchedule(value Schedule) Schedule {
	times := normalizeTimes(value.Times)
	paused := normalizeTimes(value.PausedTimes)
	timesSet := map[string]struct{}{}
	for _, t := range times {
		timesSet[t] = struct{}{}
	}
	filteredPaused := make([]string, 0, len(paused))
	for _, t := range paused {
		if _, ok := timesSet[t]; ok {
			continue
		}
		filteredPaused = append(filteredPaused, t)
	}
	return Schedule{
		Enabled: value.Enabled, Times: times, PausedTimes: filteredPaused,
		RegisteredAtMs: value.RegisteredAtMs, LastError: value.LastError,
	}
}

func NormalizeFailurePolicy(value string) string {
	if value == "continue" {
		return "continue"
	}
	return "stop"
}

func ValidateName(value string) (string, *fault.Error) {
	name := strings.TrimSpace(value)
	if name == "" || len([]rune(name)) > 64 {
		return "", fault.BadRequest("validation.invalid_argument", "计划名称不合法", "name 长度必须在 1-64 之间")
	}
	return name, nil
}

func DedupeProfileIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]struct{}{}
	for _, id := range ids {
		normalized := strings.ToLower(strings.TrimSpace(id))
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

type revisionInput struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	FailurePolicy     string            `json:"failurePolicy"`
	TimezoneProfileID *string           `json:"timezoneProfileId"`
	Profiles          []revisionProfile `json:"profiles"`
}

type revisionProfile struct {
	ProfileID string          `json:"profileId"`
	TaskFlow  json.RawMessage `json:"taskFlow"`
}

func CanonicalJSON(value json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return json.RawMessage("null")
	}
	var decoded any
	if err := json.Unmarshal(value, &decoded); err != nil {
		normalized, _ := json.Marshal(string(value))
		return normalized
	}
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return value
	}
	return encoded
}

func ComputeRevision(p Plan, profiles []profile.Profile) string {
	byID := make(map[string]profile.Profile, len(profiles))
	for _, item := range profiles {
		byID[item.ID] = item
	}
	input := revisionInput{
		ID:                p.ID,
		Name:              p.Name,
		FailurePolicy:     NormalizeFailurePolicy(p.FailurePolicy),
		TimezoneProfileID: p.TimezoneProfileID,
		Profiles:          make([]revisionProfile, 0, len(p.ProfileIDs)),
	}
	for _, profileID := range p.ProfileIDs {
		item, ok := byID[profileID]
		taskFlow := json.RawMessage("[]")
		if ok {
			taskFlow = CanonicalJSON(item.TaskFlow)
		}
		input.Profiles = append(input.Profiles, revisionProfile{ProfileID: profileID, TaskFlow: taskFlow})
	}
	raw, _ := json.Marshal(input)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
