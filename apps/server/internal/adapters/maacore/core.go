package maacore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

const (
	sessionDestroyBudget = 5 * time.Second
	coreUnloadBudget     = 10 * time.Second
	reloadLockPollPeriod = 20 * time.Millisecond
	idlePollInterval     = 100 * time.Millisecond
	eventQueueCapacity   = 4096
)

type Options struct {
	LibraryPath  string
	UserDir      string
	ResourceRoot string
	Limits       maa.Limits
}

type Core struct {
	opts    Options
	version string
	loadErr error

	mu          sync.Mutex
	opMu        sync.Mutex
	reloadMu    sync.RWMutex
	native      *maa.Core
	session     *maa.Session
	connSig     string
	connected   bool
	poisoned    bool
	reloading   bool
	faultCause  string
	closing     bool
	lastConn    usecase.CoreConnection
	lastConnSet bool
	resources   *resourceLoader

	events   chan usecase.CoreEvent
	faults   chan usecase.CoreFault
	closedCh chan struct{}
	pumpWG   sync.WaitGroup
}

func NewManager(opts Options) *Core {
	c := &Core{
		opts:   opts,
		events: make(chan usecase.CoreEvent, eventQueueCapacity),
		faults: make(chan usecase.CoreFault, 4), closedCh: make(chan struct{}),
	}
	if err := c.openNative(opts); err != nil {
		c.loadErr = err
	}
	return c
}

func Open(opts Options) (*Core, error) {
	c := NewManager(opts)
	if c.loadErr != nil {
		return nil, c.loadErr
	}
	return c, nil
}

func (c *Core) openNative(opts Options) error {
	if strings.TrimSpace(opts.LibraryPath) == "" || strings.TrimSpace(opts.UserDir) == "" || strings.TrimSpace(opts.ResourceRoot) == "" {
		return errors.New("maacore: library path, user dir and resource root are required")
	}
	nativeCore, err := maa.Open(maa.Config{
		LibraryPath: opts.LibraryPath, UserDir: opts.UserDir,
		ResourceRoot: opts.ResourceRoot, Limits: opts.Limits,
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.opts = opts
	c.version = nativeCore.Version()
	c.native = nativeCore
	c.resources = &resourceLoader{loaded: map[string]bool{}}
	c.loadErr = nil
	c.mu.Unlock()
	return nil
}

func (c *Core) LoadError() error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loadErr
}

func (c *Core) Version() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version
}

func (c *Core) Available() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.native != nil && !c.closing && !c.poisoned && !c.reloading
}

func (c *Core) State() usecase.CoreState {
	if c == nil {
		return usecase.CoreState{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return usecase.CoreState{
		Available: c.native != nil && !c.closing && !c.poisoned && !c.reloading,
		Version:   c.version, Connected: c.connected, Poisoned: c.poisoned,
	}
}

func (c *Core) Events() <-chan usecase.CoreEvent {
	if c == nil {
		return closedEvents()
	}
	return c.events
}

func (c *Core) Faults() <-chan usecase.CoreFault {
	if c == nil {
		return nil
	}
	return c.faults
}

var closedEventsCh = func() chan usecase.CoreEvent {
	ch := make(chan usecase.CoreEvent)
	close(ch)
	return ch
}()

func closedEvents() <-chan usecase.CoreEvent {
	return closedEventsCh
}

func (c *Core) StartTask(ctx context.Context, taskType string, params json.RawMessage) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := acquireReload(ctx, c.reloadMu.TryRLock); err != nil {
		return err
	}
	defer c.reloadMu.RUnlock()

	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	session := c.session
	poisoned := c.poisoned
	closing := c.closing
	reloading := c.reloading
	native := c.native
	c.mu.Unlock()
	if session == nil || closing || poisoned || reloading || native == nil {
		return usecase.ErrCoreUnavailable
	}
	wireType, wireParams, requestErr := task.CoreRequest(taskType, params)
	if requestErr != nil {
		return requestErr
	}
	if _, err := session.AppendTask(wireType, wireParams); err != nil {
		if isUnavailableErr(err) {
			return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
		}
		return err
	}
	if err := session.Start(); err != nil {
		if isUnavailableErr(err) {
			return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
		}
		return err
	}
	return nil
}

func isUnavailableErr(err error) bool {
	return errors.Is(err, maa.ErrClosed) || errors.Is(err, maa.ErrUnavailable) ||
		errors.Is(err, maa.ErrProtocol) || errors.Is(err, maa.ErrEventOverflow)
}

func (c *Core) Stop(ctx context.Context) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := acquireReload(ctx, c.reloadMu.TryRLock); err != nil {
		return err
	}
	defer c.reloadMu.RUnlock()

	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	session := c.session
	closing := c.closing
	reloading := c.reloading
	c.mu.Unlock()
	if session == nil || closing || reloading {
		return usecase.ErrCoreUnavailable
	}
	if err := session.Stop(); err != nil {
		if isUnavailableErr(err) {
			return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
		}
		return err
	}
	return nil
}

func (c *Core) WaitIdle(ctx context.Context) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := acquireReload(ctx, c.reloadMu.TryRLock); err != nil {
		return err
	}
	defer c.reloadMu.RUnlock()

	c.mu.Lock()
	session := c.session
	closing := c.closing
	reloading := c.reloading
	c.mu.Unlock()
	if session == nil || closing || reloading {
		return usecase.ErrCoreUnavailable
	}
	ticker := time.NewTicker(idlePollInterval)
	defer ticker.Stop()
	for {
		running, err := session.Running()
		if err != nil {
			if isUnavailableErr(err) {
				return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
			}
			return err
		}
		if !running {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
