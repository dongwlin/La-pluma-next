package native

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

type Functions = api

type Capabilities struct {
	ImageBGR     bool
	AttachWindow bool
	MapLevelKey  bool
	ItemName     bool
}

type loadedHandle struct {
	handle uintptr
	close  func(uintptr) error
}

type APITable struct {
	funcs   *Functions
	caps    Capabilities
	handles []loadedHandle
}

func (t *APITable) Functions() *Functions { return t.funcs }

func (t *APITable) Capabilities() Capabilities { return t.caps }

func (t *APITable) Unload() error {
	if t == nil || t.funcs == nil {
		return nil
	}
	if err := t.handles[0].close(t.handles[0].handle); err != nil {
		return err
	}
	for _, handle := range t.handles[1:] {
		_ = handle.close(handle.handle)
	}
	t.funcs = nil
	t.handles = nil
	RestoreSignalHandlers()
	return nil
}

func Load(path string) (*APITable, *LoadError) {
	normalized, err := normalizeLibraryPath(path)
	if err != nil {
		return nil, &LoadError{Op: LoadOpen, Path: normalized, Err: err}
	}
	SaveSignalHandlers()
	ldr := NewLoader()
	handle, err := ldr.open(normalized)
	if err != nil {
		RestoreSignalHandlers()
		return nil, &LoadError{Op: LoadOpen, Path: normalized, Err: err}
	}
	handles := []loadedHandle{{handle: handle, close: ldr.close}}
	for _, plugin := range ldr.preload(filepath.Dir(normalized)) {
		handles = append(handles, loadedHandle{handle: plugin, close: ldr.close})
	}

	table := new(api)
	caps := Capabilities{}
	result := &APITable{funcs: table, caps: caps, handles: handles}
	for _, spec := range symbolSpecs(table) {
		if !specApplicable(spec) {
			continue
		}
		addr, err := ldr.lookup(handle, spec.Name)
		if err != nil {
			if spec.Policy == required {
				return nil, loadFailure(result, LoadLookup, normalized, spec.Name, err)
			}
			continue
		}
		if err := registerSymbol(spec, addr); err != nil {
			return nil, loadFailure(result, LoadRegister, normalized, spec.Name, err)
		}
		if spec.Policy != optional {
			continue
		}
		switch spec.Name {
		case "AsstGetImageBgr":
			caps.ImageBGR = true
		case "AsstAsyncAttachWindow":
			caps.AttachWindow = true
		case "AsstGetMapLevelKey":
			caps.MapLevelKey = true
		case "AsstGetItemName":
			caps.ItemName = true
		}
	}
	result.caps = caps
	return result, nil
}

func loadFailure(table *APITable, op LoadOp, path, symbol string, cause error) *LoadError {
	if table != nil {
		if err := table.Unload(); err != nil {
			return &LoadError{Op: LoadCleanup, Path: path, Symbol: symbol, Err: errors.Join(cause, err)}
		}
	}
	return &LoadError{Op: op, Path: path, Symbol: symbol, Err: cause}
}

func specApplicable(spec symbolSpec) bool {
	return spec.Platform == allPlatforms ||
		(spec.Platform == windowsOnly && runtime.GOOS == "windows")
}

func registerSymbol(spec symbolSpec, addr uintptr) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("purego registration panicked: %v", r)
		}
	}()
	purego.RegisterFunc(spec.Target, addr)
	return nil
}
