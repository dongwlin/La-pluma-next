//go:build linux || darwin

package native

import (
	"sync"

	"github.com/ebitengine/purego"
)

func nativeCallback(msg int32, detailsJSON *byte, customArg uintptr) {
	dispatchCallback(msg, detailsJSON, customArg)
}

var nativeCallbackTrampoline = sync.OnceValue(func() uintptr {
	return purego.NewCallback(nativeCallback)
})

func CallbackTrampoline() uintptr {
	return nativeCallbackTrampoline()
}

var _ unixCallback = nativeCallback
