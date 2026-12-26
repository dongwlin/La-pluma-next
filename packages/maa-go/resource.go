package maa

import (
	"fmt"
	"runtime"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

// LoadResource loads an additional resource root into the open Core. The root
// must be absolute and contain resource/. It returns ErrClosed after Close and
// ErrRejected when the native loader rejects the root.
func (c *Core) LoadResource(root string) error {
	if c == nil || c.done == nil {
		return ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != coreOpen {
		return ErrClosed
	}
	if err := validate.Path("Config.ResourceRoot", root, c.limits.MaxInputBytes); err != nil {
		return err
	}
	rootPtr, rootBuf := native.CString(root)
	ret := c.table.Functions().LoadResource(rootPtr)
	runtime.KeepAlive(rootBuf)
	if ret == 0 {
		return fmt.Errorf("maa: AsstLoadResource(%q) returned false: %w", root, ErrRejected)
	}
	return nil
}
