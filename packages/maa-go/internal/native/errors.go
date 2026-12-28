package native

import "fmt"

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

type LoadError struct {
	Op     LoadOp
	Path   string
	Symbol string
	Err    error
}

func (e *LoadError) Error() string {
	switch e.Op {
	case LoadOpen:
		return fmt.Sprintf("maa: load library %q: %v", e.Path, e.Err)
	case LoadLookup:
		return fmt.Sprintf("maa: resolve symbol %q in %q: %v", e.Symbol, e.Path, e.Err)
	case LoadRegister:
		return fmt.Sprintf("maa: register symbol %q from %q: %v", e.Symbol, e.Path, e.Err)
	default:
		return fmt.Sprintf("maa: load library %q (op %v): %v", e.Path, e.Op, e.Err)
	}
}

func (e *LoadError) Unwrap() error { return e.Err }
