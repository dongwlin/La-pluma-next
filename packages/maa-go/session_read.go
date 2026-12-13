package maa

import (
	"fmt"
	"math"
	"runtime"
	"unsafe"
)

func readOutput[T any](initial, max, elementSize int64, limitErr error, read func([]T) uint64) ([]T, error) {
	size := initial
	if size > max {
		size = max
	}
	if size < 1 {
		size = 1
	}
	for {
		if size > int64(math.MaxInt)/elementSize {
			return nil, fmt.Errorf("maa: output capacity %d exceeds the platform int range: %w", size, ErrOutputInvalid)
		}
		buf := make([]T, int(size))
		ret := read(buf)
		if ret == nullSizeSentinel {
			if size >= max {
				return nil, fmt.Errorf("maa: output probing reached the limit %d: %w", max, limitErr)
			}
			size *= 2
			if size > max {
				size = max
			}
			continue
		}
		if ret > uint64(size) {
			return nil, fmt.Errorf("maa: native output length %d exceeds capacity %d: %w", ret, size, ErrOutputInvalid)
		}
		return buf[:int(ret)], nil
	}
}

func (s *Session) capabilityErr(available bool) error {
	if s == nil || s.done == nil {
		return ErrClosed
	}
	if err := s.lifecycleErr(); err != nil {
		return err
	}
	if !available {
		return fmt.Errorf("maa: capability is not available: %w", ErrUnsupported)
	}
	return nil
}

// ImagePNG reads the cached image as PNG. It does not trigger a screenshot.
func (s *Session) ImagePNG() ([]byte, error) {
	if s == nil || s.done == nil {
		return nil, ErrClosed
	}
	var png []byte
	err := s.withHandle(nil, func(handle uintptr) error {
		var err error
		png, err = readOutput(imagePNGInitial, s.limit.MaxImageBytes, 1, ErrImageLimit, func(buf []byte) uint64 {
			ret := s.table.Functions().GetImage(handle, unsafe.Pointer(&buf[0]), uint64(len(buf)))
			runtime.KeepAlive(buf)
			return ret
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return png, nil
}

// ImageBGR reads the cached image as raw BGR bytes. It returns ErrUnsupported
// when AsstGetImageBgr is missing.
func (s *Session) ImageBGR() ([]byte, error) {
	if s == nil || s.done == nil {
		return nil, ErrClosed
	}
	if err := s.capabilityErr(s.caps.ImageBGR); err != nil {
		return nil, err
	}
	var bgr []byte
	err := s.withHandle(nil, func(handle uintptr) error {
		var err error
		bgr, err = readOutput(imageBGRInitial, s.limit.MaxImageBytes, 1, ErrImageLimit, func(buf []byte) uint64 {
			ret := s.table.Functions().GetImageBgr(handle, unsafe.Pointer(&buf[0]), uint64(len(buf)))
			runtime.KeepAlive(buf)
			return ret
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return bgr, nil
}

// UUID reads the device UUID using the native length. It does not require a
// trailing NUL.
func (s *Session) UUID() (string, error) {
	if s == nil || s.done == nil {
		return "", ErrClosed
	}
	var uuid string
	err := s.withHandle(nil, func(handle uintptr) error {
		raw, err := readOutput(int64(64), uuidBufferMax, 1, ErrOutputInvalid, func(buf []byte) uint64 {
			ret := s.table.Functions().GetUUID(handle, &buf[0], uint64(len(buf)))
			runtime.KeepAlive(buf)
			return ret
		})
		if err != nil {
			return err
		}
		uuid = string(raw)
		return nil
	})
	if err != nil {
		return "", err
	}
	return uuid, nil
}

// Tasks reads the queued task IDs. Capacities and native counts are int32
// elements, not bytes.
func (s *Session) Tasks() ([]TaskID, error) {
	if s == nil || s.done == nil {
		return nil, ErrClosed
	}
	var tasks []TaskID
	err := s.withHandle(nil, func(handle uintptr) error {
		raw, err := readOutput(int64(64), tasksBufferMax, 4, ErrOutputInvalid, func(buf []int32) uint64 {
			ret := s.table.Functions().GetTasksList(handle, &buf[0], uint64(len(buf)))
			runtime.KeepAlive(buf)
			return ret
		})
		if err != nil {
			return err
		}
		tasks = make([]TaskID, len(raw))
		for i, id := range raw {
			tasks[i] = TaskID(id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tasks, nil
}
