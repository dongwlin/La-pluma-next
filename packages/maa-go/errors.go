package maa

import (
	"errors"
	"fmt"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

var (
	// ErrClosed reports that the object lifecycle has ended.
	ErrClosed = errors.New("maa: object is closed")

	// ErrBusy reports a temporarily occupied slot; retry after it is released.
	ErrBusy = errors.New("maa: object is busy")

	// ErrAlreadyOpen reports that this process already has a Core.
	ErrAlreadyOpen = errors.New("maa: a Core is already open in this process")

	// ErrUnavailable reports that this process can no longer provide the
	// operation; a new process is required.
	ErrUnavailable = errors.New("maa: operation is unavailable in this process")

	// ErrUnloadFailed reports that the native library could not be unloaded;
	// the Core remains unusable for reload.
	ErrUnloadFailed = errors.New("maa: native library unload failed")

	// ErrUnsupported reports a missing platform or native capability.
	ErrUnsupported = errors.New("maa: not supported")

	// ErrInvalidInput reports a failed pure-Go input validation.
	ErrInvalidInput = validate.ErrInvalidInput

	// ErrRejected reports a native rejection without a structured reason.
	ErrRejected = errors.New("maa: native call rejected the request")

	// ErrProtocol reports a fatal protocol violation. Fault is already closed
	// when an error wrapping ErrProtocol is returned.
	ErrProtocol = errors.New("maa: binding protocol violation")

	// ErrOutputInvalid reports invalid output from a single read. It is not
	// fatal and does not fault the session.
	ErrOutputInvalid = errors.New("maa: invalid native output")

	// ErrImageLimit reports that image buffer probing reached MaxImageBytes.
	ErrImageLimit = errors.New("maa: image buffer limit reached")

	// ErrEventOverflow reports that an event exceeded MaxEventBytes or the
	// public event queue was full. It faults the session.
	ErrEventOverflow = errors.New("maa: event overflow")

	// ErrOperationLimit reports that MaxPendingCalls was reached; the
	// submission is rejected without faulting the session.
	ErrOperationLimit = errors.New("maa: pending operation limit reached")
)

type LoadOp uint8

const (
	LoadOpen LoadOp = iota + 1
	LoadLookup
	LoadRegister
	LoadCleanup
)

func (op LoadOp) String() string {
	switch op {
	case LoadOpen:
		return "open"
	case LoadLookup:
		return "lookup"
	case LoadRegister:
		return "register"
	case LoadCleanup:
		return "cleanup"
	default:
		return fmt.Sprintf("LoadOp(%d)", uint8(op))
	}
}

// LoadError reports a failure while opening the native library or resolving
// and registering its symbols.
type LoadError struct {
	Op     LoadOp
	Path   string
	Symbol string
	Err    error
}

func (e *LoadError) Error() string {
	switch e.Op {
	case LoadOpen:
		return fmt.Sprintf("maa: load %q: %v", e.Path, e.Err)
	case LoadLookup:
		return fmt.Sprintf("maa: resolve symbol %q in %q: %v", e.Symbol, e.Path, e.Err)
	case LoadRegister:
		return fmt.Sprintf("maa: register symbol %q in %q: %v", e.Symbol, e.Path, e.Err)
	default:
		return fmt.Sprintf("maa: load %q (%v): %v", e.Path, e.Op, e.Err)
	}
}

func (e *LoadError) Unwrap() error { return e.Err }

// FaultError is the first fault of a Session. Raw holds at most 4096 bytes of
// the offending message and is an independent copy.
type FaultError struct {
	MessageID MessageID
	Raw       []byte
	Err       error
}

func (e *FaultError) Error() string {
	return fmt.Sprintf("maa: session fault at message %d: %v", e.MessageID, e.Err)
}

func (e *FaultError) Unwrap() error { return e.Err }
