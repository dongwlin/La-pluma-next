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
		done := make(chan error, 1)
		go func() { done <- nativeCore.Close() }()
		budget := sessionDestroyBudget
		if deadline, ok := ctx.Deadline(); ok {
			if remaining := time.Until(deadline); remaining > 0 && remaining < budget {
				budget = remaining
			}
		}
		timer := time.NewTimer(budget)
		select {
		case err := <-done:
			timer.Stop()
			if err != nil && !errors.Is(err, maa.ErrClosed) {
				causes = append(causes, err)
			}
		case <-timer.C:
			causes = append(causes, fmt.Errorf("maacore: core close exceeded %s", budget))
		}
	}
	c.mu.Lock()
	c.native = nil
	c.mu.Unlock()
	return errors.Join(causes...)
}

func closeSessionWithBudgetContext(ctx context.Context, sess *maa.Session, budget time.Duration) error {
	if sess == nil {
		return nil
	}
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < budget {
			budget = remaining
		}
	}
	return closeSessionWithBudget(sess, budget)
}
