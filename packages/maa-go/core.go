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
	coreClosing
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
// A failed load or initialization unloads the library and leaves the process
// available for another Open; a failed cleanup makes this process permanently
// unavailable.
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
		if loadErr.Op == native.LoadCleanup {
			return nil, failCommitted(gate, mapped)
		}
		gate.mu.Lock()
		if gate.phase == processOpening {
			gate.phase = processUnused
		}
		gate.mu.Unlock()
		return nil, mapped
	}

	funcs := table.Functions()
	if funcs == nil {
		return nil, failOpen(gate, table, fmt.Errorf("maa: loader returned an empty function table"))
	}
	version, ok := native.CopyBoundedString(funcs.GetVersion(), borrowedStringLimit)
	if !ok {
		return nil, failOpen(gate, table, fmt.Errorf("maa: AsstGetVersion returned an unreadable string"))
	}
	if nullSize := funcs.GetNullSize(); nullSize != nullSizeSentinel {
		return nil, failOpen(gate, table, fmt.Errorf("maa: AsstGetNullSize returned %#x, want %#x", nullSize, nullSizeSentinel))
	}

	dir, dirBuf := native.CString(cfg.UserDir)
	ret := funcs.SetUserDir(dir)
	runtime.KeepAlive(dirBuf)
	if ret == 0 {
		return nil, failOpen(gate, table, fmt.Errorf("maa: AsstSetUserDir(%q) returned false: %w", cfg.UserDir, ErrRejected))
	}
	for i, opt := range cfg.Static {
		value, valueBuf := native.CString(opt.Value)
		ret := funcs.SetStaticOption(int32(opt.Key), value)
		runtime.KeepAlive(valueBuf)
		if ret == 0 {
			return nil, failOpen(gate, table, fmt.Errorf("maa: AsstSetStaticOption(key=%d, Static[%d]) returned false: %w", opt.Key, i, ErrRejected))
		}
	}
	root, rootBuf := native.CString(cfg.ResourceRoot)
	ret = funcs.LoadResource(root)
	runtime.KeepAlive(rootBuf)
	if ret == 0 {
		return nil, failOpen(gate, table, fmt.Errorf("maa: AsstLoadResource(%q) returned false: %w", cfg.ResourceRoot, ErrRejected))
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

func failOpen(gate *processGate, table *native.APITable, cause error) error {
	if err := table.Unload(); err != nil {
		return failCommitted(gate, errors.Join(cause, fmt.Errorf("maa: unload after failed open: %w: %v", ErrUnloadFailed, err)))
	}
	gate.mu.Lock()
	if gate.phase == processOpening {
		gate.phase = processUnused
		gate.initErr = nil
	}
	gate.mu.Unlock()
	return cause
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

// Done is closed after Close or Unload has finished all cleanup.
func (c *Core) Done() <-chan struct{} {
	if c == nil || c.done == nil {
		return closedSignal
	}
	return c.done
}

// Unload closes the native library after the active Session has been closed.
// It returns ErrBusy while a Session is still live. A failed unload leaves the
// Core open and reusable; a successful unload makes this process available for
// another Open, and a repeated Unload returns nil.
func (c *Core) Unload() error {
	if c == nil || c.done == nil {
		return ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == coreClosed {
		return nil
	}
	if c.session != nil && !c.session.isClosed() {
		return ErrBusy
	}
	if err := c.table.Unload(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnloadFailed, err)
	}
	c.state = coreClosed
	c.table = nil
	close(c.done)
	gate := processGateGlobal
	gate.mu.Lock()
	if gate.phase == processOpen {
		gate.phase = processUnused
		gate.initErr = nil
	}
	gate.mu.Unlock()
	return nil
}

// Close closes the active Session, unloads the native library and returns the
// Session final error or nil. It is idempotent and safe for concurrent use.
// While Close is in progress NewSession, LoadResource and queries return
// ErrClosed; a failed unload leaves the Core open and reusable.
func (c *Core) Close() error {
	if c == nil || c.done == nil {
		return ErrClosed
	}
	c.mu.Lock()
	if c.state == coreClosed {
		err := c.finalErr
		c.mu.Unlock()
		return err
	}
	if c.state == coreOpen {
		c.state = coreClosing
	}
	session := c.session
	c.mu.Unlock()

	var sessionErr error
	if session != nil {
		sessionErr = session.Close()
	}
	c.mu.Lock()
	c.finalErr = sessionErr
	c.mu.Unlock()

	unloadErr := c.Unload()
	if unloadErr != nil {
		c.mu.Lock()
		if c.state == coreClosing {
			c.state = coreOpen
		}
		c.mu.Unlock()
		return errors.Join(sessionErr, unloadErr)
	}
	return sessionErr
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

	s := newSession(c.table, c.limits, sessionAllowsEmptyADBPath(opts))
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
