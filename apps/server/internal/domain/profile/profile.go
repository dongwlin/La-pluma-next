package profile

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/id"
)

const (
	RuntimeStopNever       = "never"
	RuntimeStopOnCloseDown = "onCloseDown"

	RuntimeStartAuto   = "auto"
	RuntimeStartManual = "manual"

	PresetWaydroid  = "waydroid"
	PresetPlayCover = "playcover"
)

type Connection struct {
	ADBPath       string         `json:"adb_path,omitempty"`
	Address       string         `json:"address,omitempty"`
	Config        string         `json:"config,omitempty"`
	Preset        string         `json:"preset,omitempty"`
	ClientType    string         `json:"client_type,omitempty"`
	AutoReconnect *bool          `json:"auto_reconnect,omitempty"`
	RuntimeStop   string         `json:"runtime_stop,omitempty"`
	RuntimeStart  string         `json:"runtime_start,omitempty"`
	LegacyPreset  string         `json:"legacyPreset,omitempty"`
	Extra         map[string]any `json:"-"`
}
}

func NormalizeRuntimeStop(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), RuntimeStopOnCloseDown) {
		return RuntimeStopOnCloseDown
	}
	return RuntimeStopNever
}

func NormalizeRuntimeStart(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case RuntimeStartManual, "false", "0", "off":
		return RuntimeStartManual
	default:
		return RuntimeStartAuto
	}
}

func RuntimePreset(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "waydroid":
		return PresetWaydroid
	case "playcover", "playtools":
		return PresetPlayCover
	default:
		return ""
	}
}

func (c Connection) ClientTypeOrDefault(defaultType string) string {
	if strings.TrimSpace(c.ClientType) != "" {
		return strings.TrimSpace(c.ClientType)
	}
	if strings.TrimSpace(defaultType) != "" {
		return strings.TrimSpace(defaultType)
	}
	return "Official"
}

type TaskFlowEntry struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Type            string          `json:"type"`
	Params          json.RawMessage `json:"params"`
	Enabled         *bool           `json:"enabled,omitempty"`
	Required        *bool           `json:"required,omitempty"`
	DaysOfWeek      []int           `json:"daysOfWeek,omitempty"`
	DailyOnce       bool            `json:"dailyOnce,omitempty"`
	TriggerInterval string          `json:"triggerInterval,omitempty"`
}

func (e TaskFlowEntry) IsEnabled() bool {
	return e.Enabled == nil || *e.Enabled
}

func (e TaskFlowEntry) IsRequired() bool {
	return e.Required == nil || *e.Required
}

type Profile struct {
	ID              string
	Name            string
	Connection      Connection
	InstanceOptions map[string]any
	TaskFlow        json.RawMessage
	Active          bool
	CreatedAtMs     int64
	UpdatedAtMs     int64
}

func (p Profile) ParseTaskFlow() ([]TaskFlowEntry, error) {
	if len(p.TaskFlow) == 0 || string(p.TaskFlow) == "null" {
		return []TaskFlowEntry{}, nil
	}
	var entries []TaskFlowEntry
	if err := json.Unmarshal(p.TaskFlow, &entries); err != nil {
		return nil, fault.Wrap(fault.BadRequest("profile.task_flow_invalid", "任务流程不合法", "taskFlow 必须是数组"), err)
	}
	return entries, nil
}

type CreateInput struct {
	Name            string
	TaskFlow        json.RawMessage
	Connection      Connection
	InstanceOptions map[string]any
}

func ValidateName(value string) (string, *fault.Error) {
	name := strings.TrimSpace(value)
	if name == "" || len([]rune(name)) > 64 {
		return "", fault.BadRequest("validation.invalid_argument", "配置名称不合法", "name 长度必须在 1-64 之间")
	}
	return name, nil
}

func NormalizeID(value string) (string, *fault.Error) {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if !id.ValidV4(trimmed) {
		return "", fault.BadRequest("validation.invalid_argument", "配置 id 不合法", "profileId 必须是 UUIDv4")
	}
	return trimmed, nil
}

type ClientZone struct {
	ClientType string
	Location   *time.Location
}

func ZoneForClientType(clientType string) string {
	switch clientType {
	case "YoStarEN":
		return "Etc/GMT+7"
	case "YoStarJP":
		return "Asia/Tokyo"
	case "YoStarKR":
		return "Asia/Seoul"
	case "Bilibili", "Txwy", "Official":
		return "Asia/Shanghai"
	default:
		return "Asia/Shanghai"
	}
}
