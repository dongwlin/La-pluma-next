package maacore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

func sessionIsDone(sess *maa.Session) bool {
	if sess == nil {
		return true
	}
	select {
	case <-sess.Done():
		return true
	default:
		return false
	}
}

func sessionFaulted(sess *maa.Session) bool {
	if sess == nil {
		return true
	}
	return sess.Err() != nil
}

func (c *Core) EnsureConnection(ctx context.Context, conn usecase.CoreConnection) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(conn.Address) == "" {
		return errors.New("maacore: address is required")
	}
	if profile.RuntimePreset(conn.Preset) != profile.PresetPlayCover && strings.TrimSpace(conn.ADBPath) == "" {
		return errors.New("maacore: adb path is required")
	}
	signature, sigErr := connectionSignature(conn)
	if sigErr != nil {
		return sigErr
	}
	options, optErr := sessionOptions(conn)
	if optErr != nil {
		return optErr
	}

	if err := acquireReload(ctx, c.reloadMu.TryRLock); err != nil {
		return err
	}
	defer c.reloadMu.RUnlock()

	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if c.native == nil || c.closing || c.reloading {
		c.mu.Unlock()
		return usecase.ErrCoreUnavailable
	}
	nativeCore := c.native
	session := c.session
	currentSig := c.connSig
	c.mu.Unlock()

	if profile.RuntimePreset(conn.Preset) == profile.PresetPlayCover {
		if err := c.ensurePlatformResource(nativeCore, "iOS"); err != nil {
			return err
		}
	}

	c.mu.Lock()
	c.lastConn = cloneCoreConnection(conn)
	c.lastConnSet = true
	c.mu.Unlock()

	var target *maa.Session
	if session != nil && !sessionIsDone(session) && !sessionFaulted(session) && currentSig == signature {
		if connected, err := session.Connected(); err == nil && connected {
			c.setConnected(true)
			return nil
		}
		target = session
	}
	if target == nil {
		if session != nil {
			c.detachSession(session)
			_ = closeSessionWithBudget(session, sessionDestroyBudget)
		}
		next, err := nativeCore.NewSession(maa.SessionOptions{Options: options})
		if err != nil {
			if errors.Is(err, maa.ErrClosed) || errors.Is(err, maa.ErrUnavailable) {
				return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
			}
			return fmt.Errorf("maacore: create session: %w", err)
		}
		c.mu.Lock()
		if c.closing || c.native != nativeCore {
			c.mu.Unlock()
			_ = closeSessionWithBudget(next, sessionDestroyBudget)
			return usecase.ErrCoreUnavailable
		}
		c.session = next
		c.connSig = signature
		c.connected = false
		c.mu.Unlock()
		c.startPump(next)
		target = next
	}

	operation, err := target.Connect(maa.ConnectConfig{
		ADBPath: conn.ADBPath, Address: conn.Address, Config: conn.Config,
	})
	if err != nil {
		c.detachSession(target)
		_ = closeSessionWithBudget(target, sessionDestroyBudget)
		if errors.Is(err, maa.ErrClosed) || errors.Is(err, maa.ErrUnavailable) {
			return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, err)
		}
		return fmt.Errorf("maacore: submit connect: %w", err)
	}
	result, waitErr := operation.Wait(ctx)
	if waitErr != nil || !result.OK {
		cause := waitErr
		if cause == nil {
			cause = fmt.Errorf("maacore: connect rejected: %w", maa.ErrRejected)
		}
		c.detachSession(target)
		_ = closeSessionWithBudget(target, sessionDestroyBudget)
		if errors.Is(cause, maa.ErrClosed) || errors.Is(cause, maa.ErrUnavailable) {
			return fmt.Errorf("%w: %v", usecase.ErrCoreUnavailable, cause)
		}
		return fmt.Errorf("maacore: connect failed: %w", cause)
	}

	c.mu.Lock()
	if c.session != target || c.closing {
		c.mu.Unlock()
		return usecase.ErrCoreUnavailable
	}
	c.connected = true
	c.poisoned = false
	c.faultCause = ""
	c.mu.Unlock()
	return nil
}

func (c *Core) setConnected(value bool) {
	c.mu.Lock()
	c.connected = value
	c.mu.Unlock()
}

func (c *Core) detachSession(sess *maa.Session) {
	c.mu.Lock()
	if c.session == sess {
		c.session = nil
		c.connSig = ""
	}
	c.connected = false
	c.mu.Unlock()
}

func (c *Core) startPump(sess *maa.Session) {
	c.pumpWG.Add(1)
	go func() {
		defer c.pumpWG.Done()
		events := sess.Events()
		faultCh := sess.Fault()
		doneCh := sess.Done()
		for {
			select {
			case event, ok := <-events:
				if !ok {
					c.reportSessionEnd(sess)
					return
				}
				converted := convertEvent(event)
				select {
				case c.events <- converted:
				case <-c.closedCh:
					return
				}
			case <-faultCh:
				cause := sess.Err()
				if cause == nil {
					cause = maa.ErrProtocol
				}
				c.reportSessionFault(sess, cause)
				return
			case <-doneCh:
				return
			case <-c.closedCh:
				return
			}
		}
	}()
}

func (c *Core) reportSessionEnd(sess *maa.Session) {
	c.mu.Lock()
	current := c.session == sess
	closing := c.closing
	reloading := c.reloading
	c.mu.Unlock()
	if !current || closing || reloading {
		return
	}
	cause := sess.Err()
	if cause == nil {
		cause = errors.New("maacore: session closed unexpectedly")
	}
	c.reportSessionFault(sess, cause)
}

func (c *Core) reportSessionFault(sess *maa.Session, cause error) {
	c.mu.Lock()
	if c.closing || c.reloading || c.session != sess {
		c.mu.Unlock()
		return
	}
	c.poisoned = true
	c.connected = false
	c.faultCause = cause.Error()
	c.mu.Unlock()

	fault := usecase.CoreFault{Reason: "session_fault", Error: cause.Error()}
	select {
	case c.faults <- fault:
	case <-c.closedCh:
		return
	}
	details, _ := json.Marshal(map[string]any{"error": cause.Error()})
	event := usecase.CoreEvent{
		Type: "SessionFault", Details: details, Raw: details, AtMs: time.Now().UnixMilli(),
	}
	select {
	case c.events <- event:
	case <-c.closedCh:
	}
	go c.recoverSessionAfterFault(sess)
}
