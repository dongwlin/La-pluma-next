package usecase

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/run"
)

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~:-]{0,127}$`)

type StepInput struct {
	Name   string          `json:"name,omitempty"`
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params,omitempty"`
}

type RunStepSnapshot struct {
	Index             int             `json:"index,omitempty"`
	Name              string          `json:"name,omitempty"`
	Type              string          `json:"type"`
	Params            json.RawMessage `json:"params"`
	Required          bool            `json:"required"`
	SourceTaskKey     string          `json:"sourceTaskKey,omitempty"`
	ProfileID         string          `json:"profileId,omitempty"`
	SkipReason        string          `json:"skipReason,omitempty"`
	MarkKey           string          `json:"markKey,omitempty"`
	MarkPeriod        string          `json:"markPeriod,omitempty"`
	MarkToken         string          `json:"markToken,omitempty"`
	DailyOnce         bool            `json:"dailyOnce,omitempty"`
	Dynamic           json.RawMessage `json:"dynamic,omitempty"`
	Smart             bool            `json:"smart,omitempty"`
	Pinned            bool            `json:"pinned,omitempty"`
	TrainingOperators []string        `json:"trainingOperators,omitempty"`
}

type RunProfileSnapshot struct {
	ProfileID       string              `json:"profileId"`
	ProfileName     string              `json:"profileName"`
	Connection      *profile.Connection `json:"connection,omitempty"`
	InstanceOptions map[string]any      `json:"instanceOptions,omitempty"`
}

type CopilotProgressEntry struct {
	StepIndex int    `json:"stepIndex"`
	EntryKey  string `json:"entryKey"`
}

type CopilotProgressContext struct {
	SetID   string                 `json:"setId"`
	Entries []CopilotProgressEntry `json:"entries"`
}

type RunInputSnapshot struct {
	ProfileID                string                  `json:"profileId,omitempty"`
	ProfileName              string                  `json:"profileName,omitempty"`
	PlanID                   string                  `json:"planId,omitempty"`
	PlanName                 string                  `json:"planName,omitempty"`
	PlanRevision             string                  `json:"planRevision,omitempty"`
	TokenID                  string                  `json:"tokenId,omitempty"`
	TokenRole                string                  `json:"tokenRole,omitempty"`
	Profiles                 []RunProfileSnapshot    `json:"profiles,omitempty"`
	Steps                    []RunStepSnapshot       `json:"steps"`
	OnFailure                string                  `json:"onFailure"`
	PauseAfterEach           bool                    `json:"pauseAfterEach"`
	AllowResourceConsumption bool                    `json:"allowResourceConsumption"`
	TimezoneClientType       string                  `json:"timezoneClientType,omitempty"`
	Connection               *profile.Connection     `json:"connection,omitempty"`
	InstanceOptions          map[string]any          `json:"instanceOptions,omitempty"`
	CopilotProgress          *CopilotProgressContext `json:"copilotProgress,omitempty"`
}

func (s *RunInputSnapshot) UnmarshalJSON(data []byte) error {
	type alias RunInputSnapshot
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if revision, ok := raw["planRevision"]; ok && len(revision) > 0 {
		trimmed := strings.TrimSpace(string(revision))
		if trimmed != "null" && !strings.HasPrefix(trimmed, "\"") {
			encoded, err := json.Marshal(trimmed)
			if err != nil {
				return err
			}
			raw["planRevision"] = encoded
		}
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var decoded alias
	if err := json.Unmarshal(normalized, &decoded); err != nil {
		return err
	}
	*s = RunInputSnapshot(decoded)
	return nil
}

type executionSnapshot struct {
	Progress run.Progress `json:"progress"`
	Steps    []run.Step   `json:"steps"`
}

type CreateRunInput struct {
	TokenID                  string
	TokenRole                string
	IdempotencyKey           string
	ProfileID                string
	Steps                    []StepInput
	OnFailure                string
	PauseAfterEach           bool
	AllowResourceConsumption bool
	DryRun                   bool
	CopilotProgress          *CopilotProgressContext
}

type PlanPreviewRequirements struct {
	ConsumesResources bool `json:"consumesResources"`
	Medicine          int  `json:"medicine"`
	Stone             int  `json:"stone"`
}

type PlanPreviewWarning struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	StepIndex *int   `json:"stepIndex,omitempty"`
}

type PlanPreview struct {
	Steps        []PlanPreviewStep       `json:"steps"`
	Warnings     []PlanPreviewWarning    `json:"warnings"`
	Requirements PlanPreviewRequirements `json:"requirements"`
}

type PlanPreviewStep struct {
	Name   string          `json:"name,omitempty"`
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params"`
}

type CreateRunResult struct {
	Run      *RunView
	Preview  *PlanPreview
	Replayed bool
}

type RunErrorView struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Details    map[string]any `json:"details,omitempty"`
	Retryable  bool           `json:"retryable"`
	StatusCode int            `json:"statusCode,omitempty"`
}

type RunLinks struct {
	Self string `json:"self"`
	Stop string `json:"stop"`
}

type RecoveryView struct {
	Source        string  `json:"source"`
	PreviousState *string `json:"previousState"`
	DeviceState   string  `json:"deviceState"`
}

type RunView struct {
	ID          string            `json:"id"`
	OperationID string            `json:"operationId"`
	State       string            `json:"state"`
	ProfileID   *string           `json:"profileId"`
	PlanID      *string           `json:"planId"`
	DeviceKey   string            `json:"deviceKey"`
	CreatedAt   string            `json:"createdAt"`
	StartedAt   *string           `json:"startedAt"`
	FinishedAt  *string           `json:"finishedAt"`
	Plan        *run.PlanSnapshot `json:"plan"`
	Progress    *run.Progress     `json:"progress"`
	Result      *run.Result       `json:"result"`
	Error       *RunErrorView     `json:"error"`
	Recovery    *RecoveryView     `json:"recovery"`
	Revision    int64             `json:"revision"`
	Links       RunLinks          `json:"links"`
}

type RunListPage struct {
	Items      []RunView `json:"items"`
	NextCursor *string   `json:"nextCursor"`
}

type RunEventView struct {
	Seq     int64           `json:"seq"`
	At      string          `json:"at"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type RunEventPage struct {
	Items      []RunEventView `json:"items"`
	NextCursor string         `json:"nextCursor"`
}

func canonicalHash(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func encodeSeqCursor(seq int64) string {
	data, _ := json.Marshal(map[string]int64{"seq": seq})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeSeqCursor(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, false
	}
	var payload struct {
		Seq int64 `json:"seq"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Seq < 0 {
		return 0, false
	}
	return payload.Seq, true
}

func encodeSequenceCursor(seq int64) string {
	data, _ := json.Marshal(map[string]int64{"sequence": seq})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeSequenceCursor(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, false
	}
	var payload struct {
		Sequence int64 `json:"sequence"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Sequence < 0 {
		return 0, false
	}
	return payload.Sequence, true
}

func fixedZoneForClientType(clientType string) *time.Location {
	switch clientType {
	case "YoStarEN":
		return time.FixedZone("UTC-7", -7*3600)
	case "YoStarJP":
		return time.FixedZone("UTC+9", 9*3600)
	case "YoStarKR":
		return time.FixedZone("UTC+9", 9*3600)
	default:
		return time.FixedZone("UTC+8", 8*3600)
	}
}

func profileIDForStep(snapshot RunInputSnapshot, index int) string {
	if index >= 0 && index < len(snapshot.Steps) && strings.TrimSpace(snapshot.Steps[index].ProfileID) != "" {
		return snapshot.Steps[index].ProfileID
	}
	return snapshot.ProfileID
}

func stepProfileID(snapshot RunInputSnapshot, step run.Step, index int) string {
	if id := strings.TrimSpace(step.ProfileID); id != "" {
		return id
	}
	return profileIDForStep(snapshot, index)
}

func profileNameForID(snapshot RunInputSnapshot, profileID string) string {
	if profileID != "" {
		for _, item := range snapshot.Profiles {
			if item.ProfileID == profileID {
				return item.ProfileName
			}
		}
	}
	if snapshot.ProfileID == profileID || profileID == "" {
		return snapshot.ProfileName
	}
	return ""
}

func stepLogFields(snapshot RunInputSnapshot, index int, fields map[string]any) map[string]any {
	return stepLogFieldsForProfile(snapshot, profileIDForStep(snapshot, index), fields)
}

func stepLogFieldsForStep(snapshot RunInputSnapshot, step run.Step, index int, fields map[string]any) map[string]any {
	return stepLogFieldsForProfile(snapshot, stepProfileID(snapshot, step, index), fields)
}

func stepLogFieldsForProfile(snapshot RunInputSnapshot, profileID string, fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields)+2)
	for key, value := range fields {
		out[key] = value
	}
	if profileID != "" {
		out["profileId"] = profileID
		if name := profileNameForID(snapshot, profileID); name != "" {
			out["profileName"] = name
		}
	}
	if snapshot.PlanID != "" {
		out["planId"] = snapshot.PlanID
	}
	return out
}

func gameDay(date time.Time, clientType string) (string, int) {
	local := date.In(fixedZoneForClientType(clientType))
	shifted := local.Add(-4 * time.Hour)
	day := shifted.Format("2006-01-02")
	weekday := shifted.Weekday()
	iso := int(weekday)
	if weekday == time.Sunday {
		iso = 7
	}
	return day, iso
}
