package maa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

// ConnectConfig is the input of Session.Connect. ADBPath must be an absolute
// path, except when the Session was created with TouchMode MacPlayTools (or
// PlayTools), where Core ignores it and any string including empty is accepted;
// Address must be non-empty; an empty Config lets Core choose General.
type ConnectConfig struct {
	ADBPath string
	Address string
	Config  string
}

func validateConnectConfig(cfg ConnectConfig, limits Limits, playTools bool) error {
	var err error
	if playTools {
		err = validate.String("ConnectConfig.ADBPath", cfg.ADBPath, true, limits.MaxInputBytes)
	} else {
		err = validate.Path("ConnectConfig.ADBPath", cfg.ADBPath, limits.MaxInputBytes)
	}
	if err != nil {
		return err
	}
	if err := validate.String("ConnectConfig.Address", cfg.Address, false, limits.MaxInputBytes); err != nil {
		return err
	}
	return validate.String("ConnectConfig.Config", cfg.Config, true, limits.MaxInputBytes)
}

// AsyncResult is the settled result of one asynchronous submission.
type AsyncResult struct {
	ID      AsyncID
	What    string
	OK      bool
	Details json.RawMessage
}

// Operation is the handle of one accepted asynchronous submission. A non-zero
// ID only proves that the submission was accepted.
type Operation struct {
	id        AsyncID
	done      chan struct{}
	settled   bool
	hasResult bool
	result    AsyncResult
	err       error
}

func newOperation(id AsyncID) *Operation {
	return &Operation{id: id, done: make(chan struct{})}
}

func (o *Operation) settle(result AsyncResult, hasResult bool, err error) {
	if o == nil || o.settled {
		return
	}
	o.settled = true
	o.result = result
	o.hasResult = hasResult
	o.err = err
	close(o.done)
}

// ID returns the asynchronous identifier. It is immutable after submission.
func (o *Operation) ID() AsyncID {
	if o == nil {
		return 0
	}
	return o.id
}

// Wait waits for the result. A nil context returns ErrInvalidInput. Cancelling
// ctx ends only this wait; a later Wait still observes the result. A rejected
// completion returns its result together with ErrRejected. Close returns
// ErrClosed and a fault returns the first fault.
func (o *Operation) Wait(ctx context.Context) (AsyncResult, error) {
	if ctx == nil {
		return AsyncResult{}, fmt.Errorf("maa: Operation.Wait requires a non-nil context: %w", ErrInvalidInput)
	}
	if o == nil || o.done == nil {
		return AsyncResult{}, ErrClosed
	}
	select {
	case <-o.done:
	case <-ctx.Done():
		select {
		case <-o.done:
		default:
			return AsyncResult{}, ctx.Err()
		}
	}
	if !o.hasResult {
		return AsyncResult{}, o.err
	}
	result := o.result
	result.Details = bytes.Clone(o.result.Details)
	return result, o.err
}

const asyncBlockFalse = uint8(0)

func (s *Session) submit(what string, check func() error, call func(handle uintptr) int32) (*Operation, error) {
	if s == nil || s.done == nil {
		return nil, ErrClosed
	}
	s.callMu.Lock()
	defer s.callMu.Unlock()

	if err := s.lifecycleErr(); err != nil {
		return nil, err
	}
	if check != nil {
		if err := check(); err != nil {
			return nil, err
		}
	}

	s.stateMu.Lock()
	if s.state != sessionOpen {
		s.stateMu.Unlock()
		return nil, ErrClosed
	}
	if s.fault != nil {
		fault := s.fault
		s.stateMu.Unlock()
		return nil, fault
	}
	if len(s.pending) >= s.limit.MaxPendingCalls {
		s.stateMu.Unlock()
		return nil, fmt.Errorf("maa: %s rejected at MaxPendingCalls %d: %w", what, s.limit.MaxPendingCalls, ErrOperationLimit)
	}
	if s.watermark == math.MaxInt32 {
		s.stateMu.Unlock()
		return nil, fmt.Errorf("maa: async id space is exhausted: %w", ErrUnavailable)
	}
	handle := s.handle
	s.submitting = true
	s.stateMu.Unlock()

	if handle == 0 {
		s.stateMu.Lock()
		s.submitting = false
		s.stateMu.Unlock()
		return nil, ErrClosed
	}

	id := call(handle)

	s.stateMu.Lock()
	s.submitting = false
	if s.fault != nil {
		s.early = nil
		fault := s.fault
		s.stateMu.Unlock()
		return nil, fault
	}
	switch {
	case id == 0:
		if s.early != nil {
			s.faultLocked(
				fmt.Errorf("maa: %s returned 0 while a completion was early: %w", what, ErrProtocol),
				MessageAsyncCallInfo, nil)
			fault := s.fault
			s.stateMu.Unlock()
			return nil, fault
		}
		s.stateMu.Unlock()
		return nil, fmt.Errorf("maa: Asst%s returned 0: %w", what, ErrRejected)
	case id < 0:
		s.faultLocked(
			fmt.Errorf("maa: %s returned negative id %d: %w", what, id, ErrProtocol),
			MessageAsyncCallInfo, nil)
		fault := s.fault
		s.stateMu.Unlock()
		return nil, fault
	case AsyncID(id) <= s.watermark:
		s.faultLocked(
			fmt.Errorf("maa: %s returned id %d not above watermark %d: %w", what, id, s.watermark, ErrProtocol),
			MessageAsyncCallInfo, nil)
		fault := s.fault
		s.stateMu.Unlock()
		return nil, fault
	}
	early := s.early
	if early != nil && early.id != AsyncID(id) {
		s.faultLocked(
			fmt.Errorf("maa: early completion id %d does not match accepted %s id %d: %w", early.id, what, id, ErrProtocol),
			MessageAsyncCallInfo, nil)
		fault := s.fault
		s.stateMu.Unlock()
		return nil, fault
	}

	op := newOperation(AsyncID(id))
	s.watermark = AsyncID(id)
	if early != nil {
		s.early = nil
		result, err := early.result()
		op.settle(result, true, err)
	} else {
		s.pending[AsyncID(id)] = op
	}
	s.stateMu.Unlock()
	return op, nil
}

// Connect submits an asynchronous device connection.
func (s *Session) Connect(cfg ConnectConfig) (*Operation, error) {
	return s.submit("Connect", func() error {
		return validateConnectConfig(cfg, s.limit, s.playTools)
	}, func(handle uintptr) int32 {
		adb, adbBuf := native.CString(cfg.ADBPath)
		address, addressBuf := native.CString(cfg.Address)
		config, configBuf := native.CString(cfg.Config)
		id := s.table.Functions().AsyncConnect(handle, adb, address, config, asyncBlockFalse)
		runtime.KeepAlive(adbBuf)
		runtime.KeepAlive(addressBuf)
		runtime.KeepAlive(configBuf)
		return id
	})
}

// Click submits an asynchronous click at (x, y).
func (s *Session) Click(x, y int) (*Operation, error) {
	return s.submit("Click", func() error {
		if int64(x) < math.MinInt32 || int64(x) > math.MaxInt32 ||
			int64(y) < math.MinInt32 || int64(y) > math.MaxInt32 {
			return fmt.Errorf("maa: Click coordinates must fit in int32: %w", ErrInvalidInput)
		}
		return nil
	}, func(handle uintptr) int32 {
		return s.table.Functions().AsyncClick(handle, int32(x), int32(y), asyncBlockFalse)
	})
}

// Screencap submits an asynchronous screenshot.
func (s *Session) Screencap() (*Operation, error) {
	return s.submit("Screencap", nil, func(handle uintptr) int32 {
		return s.table.Functions().AsyncScreencap(handle, asyncBlockFalse)
	})
}

// AttachWindow submits an asynchronous Win32 window attachment. It returns
// ErrUnsupported outside Windows or when the optional symbol is missing.
func (s *Session) AttachWindow(hwnd uintptr, cfg WindowConfig) (*Operation, error) {
	return s.submit("AttachWindow", func() error {
		if !s.caps.AttachWindow {
			return fmt.Errorf("maa: AsstAsyncAttachWindow is not available: %w", ErrUnsupported)
		}
		return nil
	}, func(handle uintptr) int32 {
		return s.table.Functions().AsyncAttachWindow(
			handle, hwnd, uint64(cfg.Screencap), uint64(cfg.Mouse), uint64(cfg.Keyboard), asyncBlockFalse)
	})
}
