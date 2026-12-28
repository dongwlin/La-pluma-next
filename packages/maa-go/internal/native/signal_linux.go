//go:build linux && (amd64 || arm64)

package native

import (
	"sync"
	"syscall"
	"unsafe"
)

type linuxSigaction struct {
	handler  uintptr
	flags    uintptr
	restorer uintptr
	mask     [2]uint32
}

var signalMu sync.Mutex

var savedSignalActions []linuxSigaction

var hostSignals = []syscall.Signal{syscall.SIGSEGV, syscall.SIGBUS, syscall.SIGABRT, syscall.SIGFPE, syscall.SIGILL}

func SaveSignalHandlers() {
	signalMu.Lock()
	defer signalMu.Unlock()
	saved := make([]linuxSigaction, 0, len(hostSignals))
	for _, sig := range hostSignals {
		var old linuxSigaction
		if err := rawSigaction(sig, nil, &old); err != nil {
			savedSignalActions = nil
			return
		}
		saved = append(saved, old)
	}
	savedSignalActions = saved
}

func RestoreSignalHandlers() {
	signalMu.Lock()
	defer signalMu.Unlock()
	if len(savedSignalActions) != len(hostSignals) {
		return
	}
	for i, sig := range hostSignals {
		_ = rawSigaction(sig, &savedSignalActions[i], nil)
	}
}

func rawSigaction(sig syscall.Signal, action, old *linuxSigaction) error {
	_, _, errno := syscall.RawSyscall6(
		syscall.SYS_RT_SIGACTION,
		uintptr(sig),
		uintptr(unsafe.Pointer(action)),
		uintptr(unsafe.Pointer(old)),
		unsafe.Sizeof(linuxSigaction{}.mask),
		0,
		0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}
