//go:build windows

package native

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	loadLibrarySearchDLLLoadDir = 0x00000100
	loadLibrarySearchSystem32   = 0x00000800
	windowsLoadFlags            = loadLibrarySearchDLLLoadDir | loadLibrarySearchSystem32
)

// controlUnitDLLs lists the two known control-unit plugins that upstream
// loads by bare name through LoadLibraryW; keep this list in sync when
// upstream adds another bare-name plugin.
var controlUnitDLLs = []string{"MaaWin32ControlUnit.dll", "MaaAdbControlUnit.dll"}

var loadLibraryExW = syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")

type windowsPrimitives struct{}

func (windowsPrimitives) open(path string) (uintptr, error) {
	pathUTF16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, _, callErr := loadLibraryExW.Call(uintptr(unsafe.Pointer(pathUTF16)), 0, windowsLoadFlags)
	if handle == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, errNullHandle
	}
	preloadControlUnits(filepath.Dir(path))
	return handle, nil
}

// preloadControlUnits lets MaaCore's later bare-name plugin loads hit the
// modules that are already loaded: LOAD_LIBRARY_SEARCH_* only applies to the
// dependency resolution of the current load and does not persist. A missing
// plugin only affects AttachWindow and TouchMode=MaaFwAdb, so failures are
// ignored silently and the process-wide search path is left untouched.
func preloadControlUnits(dir string) {
	for _, name := range controlUnitDLLs {
		pathUTF16, err := syscall.UTF16PtrFromString(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		loadLibraryExW.Call(uintptr(unsafe.Pointer(pathUTF16)), 0, windowsLoadFlags)
	}
}

func (windowsPrimitives) lookup(handle uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(handle), name)
}

func NewLoader() *Loader {
	return newLoader(windowsPrimitives{})
}
