package maacore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

func acquireReload(ctx context.Context, try func() bool) error {
	if try() {
		return nil
	}
	ticker := time.NewTicker(reloadLockPollPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if try() {
				return nil
			}
		}
	}
}

func (c *Core) Reload(ctx context.Context, opts Options) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.LibraryPath) == "" || strings.TrimSpace(opts.UserDir) == "" || strings.TrimSpace(opts.ResourceRoot) == "" {
		return errors.New("maacore: library path, user dir and resource root are required")
	}

	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return usecase.ErrCoreUnavailable
	}
	c.reloading = true
	c.mu.Unlock()
	if err := acquireReload(ctx, c.reloadMu.TryLock); err != nil {
		c.mu.Lock()
		c.reloading = false
		c.mu.Unlock()
		return fmt.Errorf("maacore: reload wait: %w", err)
	}
	defer c.reloadMu.Unlock()

	c.mu.Lock()
	if c.closing {
		c.reloading = false
		c.mu.Unlock()
		return usecase.ErrCoreUnavailable
	}
	oldNative := c.native
	oldOpts := c.opts
	session := c.session
	c.session = nil
	c.connSig = ""
	c.connected = false
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.reloading = false
		c.mu.Unlock()
	}()

	if session != nil {
		if err := closeSessionWithBudgetContext(ctx, session, sessionDestroyBudget); err != nil {
			c.mu.Lock()
			c.poisoned = true
			c.faultCause = err.Error()
			c.mu.Unlock()
			return fmt.Errorf("maacore: reload close session: %w", err)
		}
	}
	if err := c.waitPumps(ctx); err != nil {
		c.mu.Lock()
		c.poisoned = true
		c.faultCause = err.Error()
		c.mu.Unlock()
		return fmt.Errorf("maacore: reload drain events: %w", err)
	}

	if oldNative != nil {
		if err := callWithBudget(ctx, coreUnloadBudget, "core unload", oldNative.Unload); err != nil {
			c.mu.Lock()
			if errors.Is(err, maa.ErrUnloadFailed) {
				c.poisoned = false
				c.faultCause = ""
			} else {
				c.poisoned = true
				c.faultCause = err.Error()
			}
			c.mu.Unlock()
			return fmt.Errorf("maacore: reload unload: %w", err)
		}
		c.mu.Lock()
		c.native = nil
		c.mu.Unlock()
	}

	if err := c.openNative(opts); err != nil {
		rollbackErr := c.openNative(oldOpts)
		if rollbackErr != nil {
			c.mu.Lock()
			c.native = nil
			c.poisoned = true
			c.faultCause = rollbackErr.Error()
			c.mu.Unlock()
			return errors.Join(fmt.Errorf("maacore: reload open: %w", err), rollbackErr)
		}
		return fmt.Errorf("maacore: reload open: %w", err)
	}

	c.mu.Lock()
	c.poisoned = false
	c.faultCause = ""
	c.connected = false
	c.mu.Unlock()
	return nil
}

func (c *Core) waitPumps(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		c.pumpWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
