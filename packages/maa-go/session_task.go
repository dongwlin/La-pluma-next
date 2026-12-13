package maa

import (
	"encoding/json"
	"fmt"
	"runtime"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

// AppendTask appends a raw task. Unknown task types and fields are passed
// through unchanged; params must be a complete JSON object such as {}. A zero
// task ID returns ErrRejected.
func (s *Session) AppendTask(taskType string, params json.RawMessage) (TaskID, error) {
	var id int32
	err := s.withHandle(
		func() error { return validateTaskInput(taskType, params, s.limit) },
		func(handle uintptr) error {
			t, tBuf := native.CString(taskType)
			p, pBuf := native.CString(string(params))
			id = s.table.Functions().AppendTask(handle, t, p)
			runtime.KeepAlive(tBuf)
			runtime.KeepAlive(pBuf)
			return nil
		})
	if err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, fmt.Errorf("maa: AsstAppendTask returned 0: %w", ErrRejected)
	}
	return TaskID(id), nil
}

// SetTaskParams replaces the raw JSON parameters of a queued task. Params have
// the same object requirement as AppendTask.
func (s *Session) SetTaskParams(id TaskID, params json.RawMessage) error {
	return s.withHandle(
		func() error { return validate.JSONObject("params", params, s.limit.MaxInputBytes) },
		func(handle uintptr) error {
			p, pBuf := native.CString(string(params))
			ret := s.table.Functions().SetTaskParams(handle, int32(id), p)
			runtime.KeepAlive(pBuf)
			if ret == 0 {
				return fmt.Errorf("maa: AsstSetTaskParams returned false: %w", ErrRejected)
			}
			return nil
		})
}

// Start requests task queue execution. A false native result returns ErrBusy.
func (s *Session) Start() error {
	return s.withHandle(nil, func(handle uintptr) error {
		if s.table.Functions().Start(handle) == 0 {
			return fmt.Errorf("maa: AsstStart returned false; the session is already running or connecting: %w", ErrBusy)
		}
		return nil
	})
}

// Stop requests that the task queue stop. It does not cancel one async call.
func (s *Session) Stop() error {
	return s.withHandle(nil, func(handle uintptr) error {
		if s.table.Functions().Stop(handle) == 0 {
			return fmt.Errorf("maa: AsstStop returned false: %w", ErrRejected)
		}
		return nil
	})
}

// BackToHome requests that the instance return to the main screen.
func (s *Session) BackToHome() error {
	return s.withHandle(nil, func(handle uintptr) error {
		if s.table.Functions().BackToHome(handle) == 0 {
			return fmt.Errorf("maa: AsstBackToHome returned false: %w", ErrRejected)
		}
		return nil
	})
}

// Running reports whether the task queue is executing. False is a normal
// result.
func (s *Session) Running() (bool, error) {
	var running bool
	err := s.withHandle(nil, func(handle uintptr) error {
		running = s.table.Functions().Running(handle) != 0
		return nil
	})
	return running, err
}

// Connected reports whether the instance reports a connection. False is a
// normal result.
func (s *Session) Connected() (bool, error) {
	var connected bool
	err := s.withHandle(nil, func(handle uintptr) error {
		connected = s.table.Functions().Connected(handle) != 0
		return nil
	})
	return connected, err
}

func validateTaskInput(taskType string, params json.RawMessage, limits Limits) error {
	if err := validate.String("taskType", taskType, false, limits.MaxInputBytes); err != nil {
		return err
	}
	return validate.JSONObject("params", params, limits.MaxInputBytes)
}
