package maacore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

func (c *Core) Close(ctx context.Context) error {
	if c == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return nil
	}
	c.closing = true
	c.mu.Unlock()
	if err := acquireReload(ctx, c.reloadMu.TryLock); err != nil {
		return fmt.Errorf("maacore: close wait: %w", err)
	}
	defer c.reloadMu.Unlock()

	c.mu.Lock()
	nativeCore := c.native
	session := c.session
	c.session = nil
	c.connSig = ""
	c.connected = false
	c.mu.Unlock()
	close(c.closedCh)

	var causes []error
	if session != nil {
		if err := closeSessionWithBudgetContext(ctx, session, sessionDestroyBudget); err != nil {
			causes = append(causes, err)
		}
	}
	pumpsDone := make(chan struct{})
	go func() {
		c.pumpWG.Wait()
		close(pumpsDone)
	}()
	select {
	case <-pumpsDone:
		close(c.events)
	case <-ctx.Done():
		causes = append(causes, ctx.Err())
	}
	if nativeCore != nil {
		if err := callWithBudget(ctx, sessionDestroyBudget, "core close", nativeCore.Close); err != nil && !errors.Is(err, maa.ErrClosed) {
			causes = append(causes, err)
		}
	}
	c.mu.Lock()
	c.native = nil
	c.mu.Unlock()
	return errors.Join(causes...)
}

func callWithBudget(ctx context.Context, budget time.Duration, label string, call func() error) error {
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < budget {
			budget = remaining
		}
	}
	done := make(chan error, 1)
	go func() { done <- call() }()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return fmt.Errorf("maacore: %s exceeded %s", label, budget)
	}
}

func closeSessionWithBudget(sess *maa.Session, budget time.Duration) error {
	return closeSessionWithBudgetContext(context.Background(), sess, budget)
}

func closeSessionWithBudgetContext(ctx context.Context, sess *maa.Session, budget time.Duration) error {
	if sess == nil {
		return nil
	}
	err := callWithBudget(ctx, budget, "session close", sess.Close)
	if errors.Is(err, maa.ErrClosed) {
		return nil
	}
	return err
}
