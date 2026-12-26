package maacore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

const (
	sessionDestroyBudget = 5 * time.Second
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

	mu          sync.Mutex
	opMu        sync.Mutex
	native      *maa.Core
	session     *maa.Session
	connSig     string
	connected   bool
	poisoned    bool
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

func Open(opts Options) (*Core, error) {
	if strings.TrimSpace(opts.LibraryPath) == "" || strings.TrimSpace(opts.UserDir) == "" || strings.TrimSpace(opts.ResourceRoot) == "" {
		return nil, errors.New("maacore: library path, user dir and resource root are required")
	}
	nativeCore, err := maa.Open(maa.Config{
		LibraryPath: opts.LibraryPath, UserDir: opts.UserDir,
		ResourceRoot: opts.ResourceRoot, Limits: opts.Limits,
	})
	if err != nil {
		return nil, err
	}
	return &Core{
		opts: opts, version: nativeCore.Version(), native: nativeCore,
		events:   make(chan usecase.CoreEvent, eventQueueCapacity),
		faults:   make(chan usecase.CoreFault, 4),
		closedCh: make(chan struct{}),
	}, nil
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
	return c.native != nil && !c.closing && !c.poisoned
}

func (c *Core) State() usecase.CoreState {
	if c == nil {
		return usecase.CoreState{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return usecase.CoreState{
		Available: c.native != nil && !c.closing && !c.poisoned,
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

	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if c.native == nil || c.closing {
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

func closeSessionWithBudget(sess *maa.Session, budget time.Duration) error {
	if sess == nil {
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- sess.Close() }()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case err := <-done:
		if errors.Is(err, maa.ErrClosed) {
			return nil
		}
		return err
	case <-timer.C:
		return fmt.Errorf("maacore: session close exceeded %s", budget)
	}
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
	c.mu.Unlock()
	if !current || closing {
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
	if c.closing || c.session != sess {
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

func (c *Core) StartTask(ctx context.Context, taskType string, params json.RawMessage) error {
	if c == nil {
		return usecase.ErrCoreUnavailable
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	session := c.session
	poisoned := c.poisoned
	closing := c.closing
	native := c.native
	c.mu.Unlock()
	if session == nil || closing || poisoned || native == nil {
		return usecase.ErrCoreUnavailable
	}
	if _, err := session.AppendTask(taskType, params); err != nil {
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
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	session := c.session
	closing := c.closing
	c.mu.Unlock()
	if session == nil || closing {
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
	c.mu.Lock()
	session := c.session
	closing := c.closing
	c.mu.Unlock()
	if session == nil || closing {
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
