package lock

import (
	"fmt"
	"os"
	"syscall"
)

type Instance struct {
	file *os.File
}

func Acquire(path string) (*Instance, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open instance lock: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("another server instance holds %s: %w", path, err)
	}
	return &Instance{file: f}, nil
}

func (i *Instance) Release() error {
	if i == nil || i.file == nil {
		return nil
	}
	_ = syscall.Flock(int(i.file.Fd()), syscall.LOCK_UN)
	err := i.file.Close()
	i.file = nil
	return err
}
