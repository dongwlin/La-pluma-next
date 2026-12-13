package native

import (
	"fmt"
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

type APITable struct {
	funcs *Functions
	caps  Capabilities
}

func (t *APITable) Functions() *Functions { return t.funcs }

func (t *APITable) Capabilities() Capabilities { return t.caps }

func Load(path string) (*APITable, *LoadError) {
	normalized, err := normalizeLibraryPath(path)
	if err != nil {
		return nil, &LoadError{Op: LoadOpen, Path: normalized, Err: err}
	}
	ldr := NewLoader()
	handle, err := ldr.open(normalized)
	if err != nil {
		return nil, &LoadError{Op: LoadOpen, Path: normalized, Err: err}
	}

	table := new(api)
	caps := Capabilities{}
	for _, spec := range symbolSpecs(table) {
		if !specApplicable(spec) {
			continue
		}
		addr, err := ldr.lookup(handle, spec.Name)
		if err != nil {
			if spec.Policy == required {
				return nil, &LoadError{Op: LoadLookup, Path: normalized, Symbol: spec.Name, Err: err}
			}
			continue
		}
		if err := registerSymbol(spec, addr); err != nil {
			return nil, &LoadError{Op: LoadRegister, Path: normalized, Symbol: spec.Name, Err: err}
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
	return &APITable{funcs: table, caps: caps}, nil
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
