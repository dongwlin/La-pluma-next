package maa

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

const (
	defaultMaxImageBytes   int64 = 64 << 20
	defaultMaxEventBytes   int64 = 1 << 20
	defaultMaxEventCount         = 1024
	defaultMaxPendingCalls       = 128
	defaultMaxInputBytes   int64 = 1 << 20

	maxEventCountCap   = 1 << 20
	maxPendingCallsCap = 1 << 20

	imagePNGInitial int64 = 1 << 20
	imageBGRInitial int64 = 4 << 20

	uuidBufferMax  int64 = 4096
	tasksBufferMax int64 = 65536

	borrowedStringLimit = 4096
	rawPrefixLimit      = 4096
)

// Limits bounds the memory a Core or Session may allocate. Every zero field
// selects its default; negative values are rejected with ErrInvalidInput.
type Limits struct {
	// MaxImageBytes is the single PNG or BGR output buffer limit. Zero selects
	// 64 MiB.
	MaxImageBytes int64
	// MaxEventBytes is the limit for one event JSON snapshot, not a total.
	// Zero selects 1 MiB.
	MaxEventBytes int64
	// MaxEventCount is the capacity of the public Events channel. Zero selects
	// 1024.
	MaxEventCount int
	// MaxPendingCalls is the number of unsettled Operations, including the
	// submission in flight. Zero selects 128.
	MaxPendingCalls int
	// MaxInputBytes is the limit for one input string or JSON document. Zero
	// selects 1 MiB.
	MaxInputBytes int64
}

// DefaultLimits returns the limits used for zero-valued fields.
func DefaultLimits() Limits {
	return Limits{
		MaxImageBytes:   defaultMaxImageBytes,
		MaxEventBytes:   defaultMaxEventBytes,
		MaxEventCount:   defaultMaxEventCount,
		MaxPendingCalls: defaultMaxPendingCalls,
		MaxInputBytes:   defaultMaxInputBytes,
	}
}

// Config is the Open input. LibraryPath, UserDir and ResourceRoot are required.
type Config struct {
	LibraryPath  string
	UserDir      string
	ResourceRoot string
	Static       []StaticOption
	Extras       []ConnectionExtra
	Limits       Limits
}

type StaticOption struct {
	Key   StaticOptionKey
	Value string
}

type StaticOptionKey int32

const (
	StaticOptionCPUOCR StaticOptionKey = 1
	StaticOptionGPUOCR StaticOptionKey = 2
)

type InstanceOption struct {
	Key   InstanceOptionKey
	Value string
}

type InstanceOptionKey int32

const (
	InstanceOptionTouchMode       InstanceOptionKey = 2
	InstanceOptionDeploymentPause InstanceOptionKey = 3
	InstanceOptionAdbLite         InstanceOptionKey = 4
	InstanceOptionKillAdbOnExit   InstanceOptionKey = 5
	InstanceOptionClientType      InstanceOptionKey = 6
)

type ConnectionExtra struct {
	Name string
	JSON json.RawMessage
}

type SessionOptions struct {
	Options []InstanceOption
}

type Capabilities struct {
	ImageBGR     bool
	AttachWindow bool
	MapLevelKey  bool
	ItemName     bool
}

type MapLevelKey struct {
	StageID string
	Code    string
	LevelID string
	Name    string
}

func resolveLimits(l Limits) (Limits, error) {
	d := DefaultLimits()
	if l.MaxImageBytes < 0 || l.MaxEventBytes < 0 || l.MaxInputBytes < 0 ||
		l.MaxEventCount < 0 || l.MaxPendingCalls < 0 {
		return Limits{}, fmt.Errorf("maa: Limits fields must not be negative: %w", ErrInvalidInput)
	}
	if l.MaxImageBytes == 0 {
		l.MaxImageBytes = d.MaxImageBytes
	}
	if l.MaxEventBytes == 0 {
		l.MaxEventBytes = d.MaxEventBytes
	}
	if l.MaxEventCount == 0 {
		l.MaxEventCount = d.MaxEventCount
	}
	if l.MaxPendingCalls == 0 {
		l.MaxPendingCalls = d.MaxPendingCalls
	}
	if l.MaxInputBytes == 0 {
		l.MaxInputBytes = d.MaxInputBytes
	}
	maxInt := int64(math.MaxInt)
	switch {
	case l.MaxImageBytes > maxInt:
		return Limits{}, fmt.Errorf("maa: Limits.MaxImageBytes %d exceeds the platform int range: %w", l.MaxImageBytes, ErrInvalidInput)
	case l.MaxEventBytes > maxInt:
		return Limits{}, fmt.Errorf("maa: Limits.MaxEventBytes %d exceeds the platform int range: %w", l.MaxEventBytes, ErrInvalidInput)
	case l.MaxInputBytes > maxInt:
		return Limits{}, fmt.Errorf("maa: Limits.MaxInputBytes %d exceeds the platform int range: %w", l.MaxInputBytes, ErrInvalidInput)
	case l.MaxEventCount > maxEventCountCap:
		return Limits{}, fmt.Errorf("maa: Limits.MaxEventCount %d exceeds %d: %w", l.MaxEventCount, maxEventCountCap, ErrInvalidInput)
	case l.MaxPendingCalls > maxPendingCallsCap:
		return Limits{}, fmt.Errorf("maa: Limits.MaxPendingCalls %d exceeds %d: %w", l.MaxPendingCalls, maxPendingCallsCap, ErrInvalidInput)
	}
	return l, nil
}

func validateConfig(cfg Config, limits Limits) error {
	if err := validate.Path("Config.LibraryPath", cfg.LibraryPath, limits.MaxInputBytes); err != nil {
		return err
	}
	if err := validate.Path("Config.UserDir", cfg.UserDir, limits.MaxInputBytes); err != nil {
		return err
	}
	if err := validate.Path("Config.ResourceRoot", cfg.ResourceRoot, limits.MaxInputBytes); err != nil {
		return err
	}
	seenKey := make(map[StaticOptionKey]bool, len(cfg.Static))
	for i, opt := range cfg.Static {
		if opt.Key == 0 {
			return fmt.Errorf("maa: Config.Static[%d].Key must not be zero: %w", i, ErrInvalidInput)
		}
		if seenKey[opt.Key] {
			return fmt.Errorf("maa: Config.Static[%d] duplicates key %d: %w", i, opt.Key, ErrInvalidInput)
		}
		seenKey[opt.Key] = true
		if err := validate.String(fmt.Sprintf("Config.Static[%d].Value", i), opt.Value, true, limits.MaxInputBytes); err != nil {
			return err
		}
	}
	seenName := make(map[string]bool, len(cfg.Extras))
	for i, extra := range cfg.Extras {
		if err := validate.String(fmt.Sprintf("Config.Extras[%d].Name", i), extra.Name, false, limits.MaxInputBytes); err != nil {
			return err
		}
		if seenName[extra.Name] {
			return fmt.Errorf("maa: Config.Extras[%d] duplicates name %q: %w", i, extra.Name, ErrInvalidInput)
		}
		seenName[extra.Name] = true
		if err := validate.JSONObject(fmt.Sprintf("Config.Extras[%d].JSON", i), extra.JSON, limits.MaxInputBytes); err != nil {
			return err
		}
	}
	return nil
}

func sessionAllowsEmptyADBPath(opts SessionOptions) bool {
	for _, opt := range opts.Options {
		if opt.Key != InstanceOptionTouchMode {
			continue
		}
		mode := strings.TrimSpace(opt.Value)
		return strings.EqualFold(mode, "MacPlayTools") || strings.EqualFold(mode, "PlayTools")
	}
	return false
}

func validateSessionOptions(opts SessionOptions, limits Limits) error {
	seenKey := make(map[InstanceOptionKey]bool, len(opts.Options))
	for i, opt := range opts.Options {
		if opt.Key == 0 {
			return fmt.Errorf("maa: SessionOptions.Options[%d].Key must not be zero: %w", i, ErrInvalidInput)
		}
		if seenKey[opt.Key] {
			return fmt.Errorf("maa: SessionOptions.Options[%d] duplicates key %d: %w", i, opt.Key, ErrInvalidInput)
		}
		seenKey[opt.Key] = true
		if err := validate.String(fmt.Sprintf("SessionOptions.Options[%d].Value", i), opt.Value, true, limits.MaxInputBytes); err != nil {
			return err
		}
	}
	return nil
}
