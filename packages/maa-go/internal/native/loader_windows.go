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
var freeLibrary = syscall.NewLazyDLL("kernel32.dll").NewProc("FreeLibrary")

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
	return handle, nil
}

func (windowsPrimitives) close(handle uintptr) error {
	result, _, callErr := freeLibrary.Call(handle)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return errNullHandle
	}
	return nil
}

func (windowsPrimitives) lookup(handle uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(handle), name)
}

func (windowsPrimitives) preload(dir string) []uintptr {
	handles := make([]uintptr, 0, len(controlUnitDLLs))
	for _, name := range controlUnitDLLs {
		pathUTF16, err := syscall.UTF16PtrFromString(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		handle, _, _ := loadLibraryExW.Call(uintptr(unsafe.Pointer(pathUTF16)), 0, windowsLoadFlags)
		if handle != 0 {
			handles = append(handles, handle)
		}
	}
	return handles
}

func NewLoader() *Loader {
	return newLoader(windowsPrimitives{})
}
