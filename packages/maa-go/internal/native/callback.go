package native

import (
	"sync/atomic"
	"unsafe"
)

type CallbackDelivery func(msg int32, detailsJSON *byte)

type callbackSlot struct {
	gen     uintptr
	deliver CallbackDelivery
}

var callbackTarget atomic.Pointer[callbackSlot]

var callbackGeneration atomic.Uintptr

func InstallCallback(deliver CallbackDelivery) uintptr {
	gen := callbackGeneration.Add(1)
	callbackTarget.Store(&callbackSlot{gen: gen, deliver: deliver})
	return gen
}

func ClearCallback(gen uintptr) {
	for {
		current := callbackTarget.Load()
		if current == nil || current.gen != gen {
			return
		}
		if callbackTarget.CompareAndSwap(current, nil) {
			return
		}
	}
}

func dispatchCallback(msg int32, detailsJSON *byte, gen uintptr) {
	slot := callbackTarget.Load()
	if slot == nil || slot.gen != gen || slot.deliver == nil {
		return
	}
	slot.deliver(msg, detailsJSON)
}

func CopyBounded(detailsJSON *byte, maxBytes int64) ([]byte, bool) {
	if detailsJSON == nil {
		return nil, false
	}
	out := make([]byte, 0, 64)
	for i := int64(0); i <= maxBytes; i++ {
		b := *(*byte)(unsafe.Add(unsafe.Pointer(detailsJSON), i))
		if b == 0 {
			return out, true
		}
		out = append(out, b)
	}
	return nil, false
}
