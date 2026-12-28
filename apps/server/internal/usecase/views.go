package usecase

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/plan"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
)

func isoMillis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

func isoPtr(ms *int64) *string {
	if ms == nil {
		return nil
	}
	text := isoMillis(*ms)
	return &text
}

type ConnectionView struct {
	_             struct{} `json:"-" additionalProperties:"true"`
	ADBPath       string   `json:"adbPath,omitempty"`
	Address       string   `json:"address,omitempty"`
	Config        string   `json:"config,omitempty"`
	Preset        string   `json:"preset,omitempty"`
	ClientType    string   `json:"clientType,omitempty"`
	AutoReconnect *bool    `json:"autoReconnect,omitempty"`
	RuntimeStop   string   `json:"runtimeStop,omitempty"`
	RuntimeStart  string   `json:"runtimeStart,omitempty"`
	LegacyPreset  string   `json:"legacyPreset,omitempty"`
}

func ConnectionViewFrom(item profile.Connection) ConnectionView {
	view := ConnectionView{
		ADBPath: item.ADBPath, Address: item.Address, Config: item.Config, Preset: item.Preset,
		ClientType: item.ClientType, AutoReconnect: item.AutoReconnect,
		RuntimeStop:  profile.NormalizeRuntimeStop(item.RuntimeStop),
		RuntimeStart: profile.NormalizeRuntimeStart(item.RuntimeStart), LegacyPreset: item.LegacyPreset,
	}
	if len(item.Extra) > 0 {
		view.extras = cloneValues(item.Extra)
	}
	return view
}

func connectionFromView(view ConnectionView, defaults profile.Connection) profile.Connection {
	out := profile.Connection{
		ADBPath: view.ADBPath, Address: view.Address, Config: view.Config, Preset: view.Preset,
		ClientType: view.ClientType, AutoReconnect: view.AutoReconnect,
		RuntimeStop:  profile.NormalizeRuntimeStop(view.RuntimeStop),
		RuntimeStart: profile.NormalizeRuntimeStart(view.RuntimeStart), LegacyPreset: view.LegacyPreset,
	}
	if out.ADBPath == "" {
		out.ADBPath = defaults.ADBPath
	}
	if out.Address == "" {
		out.Address = defaults.Address
	}
	if out.Config == "" {
		out.Config = defaults.Config
	}
	if out.ClientType == "" {
		out.ClientType = defaults.ClientType
	}
	if len(view.extras) > 0 {
		out.Extra = cloneValues(view.extras)
	}
	return out
}

func assignConnectionField(target, source reflect.Value) {
	if !target.IsValid() || !target.CanSet() {
		return
	}
	if source.Type().AssignableTo(target.Type()) {
		target.Set(source)
		return
	}
	encoded, err := json.Marshal(source.Interface())
	if err != nil {
		return
	}
	_ = json.Unmarshal(encoded, target.Addr().Interface())
}

func mergeConnection(existing profile.Connection, patch ConnectionView, defaults profile.Connection) profile.Connection {
	out := existing
	out.Extra = cloneValues(existing.Extra)
	viewValue := reflect.ValueOf(patch)
	viewType := viewValue.Type()
	targetValue := reflect.ValueOf(&out).Elem()
	for index := 0; index < viewType.NumField(); index++ {
		field := viewType.Field(index)
		if field.PkgPath != "" {
			continue
		}
		jsonKey := strings.Split(field.Tag.Get("json"), ",")[0]
		if jsonKey == "" || jsonKey == "-" {
			continue
		}
		source := viewValue.Field(index)
		if patch.present != nil {
			if _, ok := patch.present[jsonKey]; !ok {
				continue
			}
		} else if source.IsZero() {
			continue
		}
		assignConnectionField(targetValue.FieldByName(field.Name), source)
	}
	for key, value := range patch.extras {
		if _, known := connectionViewJSONKeys[key]; known {
			continue
		}
		if out.Extra == nil {
			out.Extra = map[string]any{}
		}
		out.Extra[key] = value
	}
	if out.ADBPath == "" {
		out.ADBPath = defaults.ADBPath
	}
	if out.Address == "" {
		out.Address = defaults.Address
	}
	if out.Config == "" {
		out.Config = defaults.Config
	}
	if out.ClientType == "" {
		out.ClientType = defaults.ClientType
	}
	out.RuntimeStop = profile.NormalizeRuntimeStop(out.RuntimeStop)
	return out
}

func mergeInstanceOptions(existing, patch map[string]any) map[string]any {
	out := cloneValues(existing)
	if out == nil {
		out = map[string]any{}
	}
	for key, value := range patch {
		out[key] = value
	}
	return out
}

type ProfileView struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Active          bool            `json:"active"`
	Connection      ConnectionView  `json:"connection"`
	InstanceOptions map[string]any  `json:"instanceOptions"`
	TaskFlow        json.RawMessage `json:"taskFlow"`
	CreatedAt       string          `json:"createdAt"`
	UpdatedAt       string          `json:"updatedAt"`
}

func ProfileViewFrom(item profile.Profile) ProfileView {
	taskFlow := item.TaskFlow
	if len(taskFlow) == 0 {
		taskFlow = json.RawMessage("[]")
	}
	options := item.InstanceOptions
	if options == nil {
		options = map[string]any{}
	}
	return ProfileView{
		ID: item.ID, Name: item.Name, Active: item.Active,
		Connection: ConnectionViewFrom(item.Connection), InstanceOptions: options,
		TaskFlow: taskFlow, CreatedAt: isoMillis(item.CreatedAtMs), UpdatedAt: isoMillis(item.UpdatedAtMs),
	}
}

type ScheduleView struct {
	Enabled      bool     `json:"enabled"`
	Times        []string `json:"times"`
	PausedTimes  []string `json:"pausedTimes"`
	RegisteredAt *string  `json:"registeredAt"`
	LastError    *string  `json:"lastError"`
}

type PlanView struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	ProfileIDs        []string     `json:"profileIds"`
	FailurePolicy     string       `json:"failurePolicy"`
	Schedule          ScheduleView `json:"schedule"`
	TimezoneProfileID *string      `json:"timezoneProfileId"`
	PlanRevision      string       `json:"planRevision"`
	CreatedAt         string       `json:"createdAt"`
	UpdatedAt         string       `json:"updatedAt"`
}

func PlanViewFrom(item plan.Plan) PlanView {
	profileIDs := item.ProfileIDs
	if profileIDs == nil {
		profileIDs = []string{}
	}
	times := item.Schedule.Times
	if times == nil {
		times = []string{}
	}
	paused := item.Schedule.PausedTimes
	if paused == nil {
		paused = []string{}
	}
	return PlanView{
		ID: item.ID, Name: item.Name, ProfileIDs: profileIDs,
		FailurePolicy: plan.NormalizeFailurePolicy(item.FailurePolicy),
		Schedule: ScheduleView{
			Enabled: item.Schedule.Enabled, Times: times, PausedTimes: paused,
			RegisteredAt: isoPtr(item.Schedule.RegisteredAtMs), LastError: item.Schedule.LastError,
		},
		TimezoneProfileID: item.TimezoneProfileID, PlanRevision: item.Revision,
		CreatedAt: isoMillis(item.CreatedAtMs), UpdatedAt: isoMillis(item.UpdatedAtMs),
	}
}

type TaskInfo = task.Info
type TaskExample = task.Example
type PlanSchedule = plan.Schedule
