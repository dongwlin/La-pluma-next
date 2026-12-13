package maa

import (
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
)

type processPhase uint8

const (
	processUnused processPhase = iota
	processOpening
	processOpen
	processUsed
)

type processGate struct {
	mu      sync.Mutex
	phase   processPhase
	initErr error
}

var processGateGlobal = &processGate{phase: processUnused}

const nullSizeSentinel = ^uint64(0)

var closedSignal = func() chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}()

type coreState uint8

const (
	coreOpen coreState = iota
	coreClosed
)

// Core is one MaaCore binding for the lifetime of the process. A Core holds at
// most one Session at a time; closing a Session does not close the Core.
type Core struct {
	mu       sync.Mutex
	state    coreState
	table    *native.APITable
	version  string
	caps     Capabilities
	limits   Limits
	session  *Session
	done     chan struct{}
	finalErr error
}

// Open loads MaaCore from cfg.LibraryPath and initializes process-global state.
// Invalid configuration returns ErrInvalidInput without consuming the process.
// A failed dlopen can be retried; any later failure makes this process
// permanently unavailable.
func Open(cfg Config) (*Core, error) {
	limits, err := resolveLimits(cfg.Limits)
	if err != nil {
		return nil, err
	}
	if err := validateConfig(cfg, limits); err != nil {
		return nil, err
	}

	gate := processGateGlobal
	gate.mu.Lock()
	switch gate.phase {
	case processOpening, processOpen:
		gate.mu.Unlock()
		return nil, ErrAlreadyOpen
	case processUsed:
		prior := gate.initErr
		gate.mu.Unlock()
		return nil, errors.Join(ErrUnavailable, prior)
	}
	gate.phase = processOpening
	gate.mu.Unlock()

	table, loadErr := native.Load(cfg.LibraryPath)
	if loadErr != nil {
		mapped := convertLoadError(loadErr)
		if loadErr.Op == native.LoadOpen {
			gate.mu.Lock()
			if gate.phase == processOpening {
				gate.phase = processUnused
			}
			gate.mu.Unlock()
			return nil, mapped
		}
		return nil, failCommitted(gate, mapped)
	}

	funcs := table.Functions()
	if funcs == nil {
		return nil, failCommitted(gate, fmt.Errorf("maa: loader returned an empty function table"))
	}
	version, ok := native.CopyBoundedString(funcs.GetVersion(), borrowedStringLimit)
	if !ok {
		return nil, failCommitted(gate, fmt.Errorf("maa: AsstGetVersion returned an unreadable string"))
	}
	if nullSize := funcs.GetNullSize(); nullSize != nullSizeSentinel {
		return nil, failCommitted(gate, fmt.Errorf("maa: AsstGetNullSize returned %#x, want %#x", nullSize, nullSizeSentinel))
	}

	gate.mu.Lock()
	gate.phase = processUsed
	gate.mu.Unlock()

	dir, dirBuf := native.CString(cfg.UserDir)
	ret := funcs.SetUserDir(dir)
	runtime.KeepAlive(dirBuf)
	if ret == 0 {
		return nil, failCommitted(gate, fmt.Errorf("maa: AsstSetUserDir(%q) returned false: %w", cfg.UserDir, ErrRejected))
	}
	for i, opt := range cfg.Static {
		value, valueBuf := native.CString(opt.Value)
		ret := funcs.SetStaticOption(int32(opt.Key), value)
		runtime.KeepAlive(valueBuf)
		if ret == 0 {
			return nil, failCommitted(gate, fmt.Errorf("maa: AsstSetStaticOption(key=%d, Static[%d]) returned false: %w", opt.Key, i, ErrRejected))
		}
	}
	root, rootBuf := native.CString(cfg.ResourceRoot)
	ret = funcs.LoadResource(root)
	runtime.KeepAlive(rootBuf)
	if ret == 0 {
		return nil, failCommitted(gate, fmt.Errorf("maa: AsstLoadResource(%q) returned false: %w", cfg.ResourceRoot, ErrRejected))
	}
	for _, extra := range cfg.Extras {
		name, nameBuf := native.CString(extra.Name)
		payload, payloadBuf := native.CString(string(extra.JSON))
		funcs.SetConnectionExtras(name, payload)
		runtime.KeepAlive(nameBuf)
		runtime.KeepAlive(payloadBuf)
	}

	c := &Core{
		table:   table,
		version: version,
		caps:    capabilitiesFrom(table.Capabilities()),
		limits:  limits,
		done:    make(chan struct{}),
	}
	gate.mu.Lock()
	gate.phase = processOpen
	gate.mu.Unlock()
	return c, nil
}

func failCommitted(gate *processGate, cause error) error {
	gate.mu.Lock()
	gate.phase = processUsed
	gate.initErr = cause
	gate.mu.Unlock()
	return errors.Join(ErrUnavailable, cause)
}

func convertLoadError(err *native.LoadError) *LoadError {
	return &LoadError{
		Op:     LoadOp(err.Op),
		Path:   err.Path,
		Symbol: err.Symbol,
		Err:    err.Err,
	}
}

func capabilitiesFrom(c native.Capabilities) Capabilities {
	return Capabilities{
		ImageBGR:     c.ImageBGR,
		AttachWindow: c.AttachWindow,
		MapLevelKey:  c.MapLevelKey,
		ItemName:     c.ItemName,
	}
}

// Version returns the native version copied during Open. It remains readable
// after Close.
func (c *Core) Version() string {
	if c == nil {
		return ""
	}
	return c.version
}

// Capabilities returns the capability snapshot taken during Open. It remains
// readable after Close.
func (c *Core) Capabilities() Capabilities {
	if c == nil {
		return Capabilities{}
	}
	return c.caps
}

// Done is closed after Close has finished all cleanup.
func (c *Core) Done() <-chan struct{} {
	if c == nil || c.done == nil {
		return closedSignal
	}
	return c.done
}

// Close closes the active Session, marks the process unavailable and returns
// the Session final error or nil. It is idempotent and safe for concurrent use.
func (c *Core) Close() error {
	if c == nil || c.done == nil {
		return ErrClosed
	}
	gate := processGateGlobal
	gate.mu.Lock()
	if gate.phase == processOpen {
		gate.phase = processUsed
	}
	gate.mu.Unlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == coreClosed {
		return c.finalErr
	}
	if c.session != nil {
		c.finalErr = c.session.Close()
	} else {
		c.finalErr = nil
	}
	c.state = coreClosed
	close(c.done)
	return c.finalErr
}

// NewSession creates the Session for this Core. The previous Session must be
// closed; a second live Session returns ErrBusy.
func (c *Core) NewSession(opts SessionOptions) (*Session, error) {
	if c == nil || c.done == nil {
		return nil, ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != coreOpen {
		return nil, ErrClosed
	}
	if c.session != nil && !c.session.isClosed() {
		return nil, ErrBusy
	}
	if err := validateSessionOptions(opts, c.limits); err != nil {
		return nil, err
	}

	s := newSession(c.table, c.limits)
	gen := native.InstallCallback(s.deliver)
	s.gen = gen
	funcs := c.table.Functions()

	var (
		handle      uintptr
		creationErr error
	)
	s.callMu.Lock()
	handle = funcs.CreateEx(native.CallbackTrampoline(), gen)
	if handle != 0 {
		s.stateMu.Lock()
		s.handle = handle
		s.stateMu.Unlock()
		for i, opt := range opts.Options {
			value, valueBuf := native.CString(opt.Value)
			ret := funcs.SetInstanceOption(handle, int32(opt.Key), value)
			runtime.KeepAlive(valueBuf)
			if ret == 0 {
				creationErr = fmt.Errorf("maa: AsstSetInstanceOption(key=%d, Options[%d]) returned false: %w", opt.Key, i, ErrRejected)
				break
			}
		}
	}
	s.callMu.Unlock()

	if handle == 0 {
		if closeErr := s.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, fmt.Errorf("maa: AsstCreateEx returned a null handle: %w", ErrRejected)
	}
	if creationErr != nil {
		if closeErr := s.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, creationErr
	}
	if fault := s.currentFault(); fault != nil {
		_ = s.Close()
		return nil, fault
	}
	c.session = s
	return s, nil
}
