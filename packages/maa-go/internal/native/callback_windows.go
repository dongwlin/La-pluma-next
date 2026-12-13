//go:build windows

package native

import (
	"sync"

	"github.com/ebitengine/purego"
)

func nativeCallback(msg int32, detailsJSON *byte, customArg uintptr) uintptr {
	dispatchCallback(msg, detailsJSON, customArg)
	return 0
}

var nativeCallbackTrampoline = sync.OnceValue(func() uintptr {
	return purego.NewCallback(nativeCallback)
})

func CallbackTrampoline() uintptr {
	return nativeCallbackTrampoline()
}

var _ windowsCallback = nativeCallback
