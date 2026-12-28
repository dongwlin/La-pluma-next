package maa

import (
	"sync"
	"sync/atomic"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
)

type sessionState uint8

const (
	sessionOpen sessionState = iota
	sessionClosing
	sessionClosed
)

// Session is one native instance created by Core.NewSession. It is the only
// observer of its callback messages and owns the public Events channel.
type Session struct {
	table *native.APITable
	caps  native.Capabilities
	limit Limits

	gen    uintptr
	handle uintptr

	callMu  sync.Mutex
	stateMu sync.Mutex

	state    sessionState
	fault    error
	finalErr error

	faultCh   chan struct{}
	done      chan struct{}
	closeDone chan struct{}

	events     chan Event
	eventCh    <-chan Event
	pending    map[AsyncID]*Operation
	early      *completion
	watermark  AsyncID
	submitting bool

	callbackGate bool
	playTools    bool
	callbackWG   sync.WaitGroup

	seq  atomic.Uint64
	lost atomic.Uint64
}

func newSession(table *native.APITable, limits Limits, playTools bool) *Session {
	events := make(chan Event, limits.MaxEventCount)
	return &Session{
		table:        table,
		caps:         table.Capabilities(),
		limit:        limits,
		state:        sessionOpen,
		faultCh:      make(chan struct{}),
		done:         make(chan struct{}),
		closeDone:    make(chan struct{}),
		events:       events,
		eventCh:      events,
		pending:      make(map[AsyncID]*Operation),
		playTools:    playTools,
		callbackGate: true,
	}
}

// Close destroys the native instance, drains callbacks, settles outstanding
// Operations, closes Events and then Done. It is idempotent and safe for
// concurrent use. Close never calls Stop.
func (s *Session) Close() error {
	if s == nil || s.done == nil {
		return ErrClosed
	}

	s.stateMu.Lock()
	switch s.state {
	case sessionClosed:
		err := s.finalErr
		s.stateMu.Unlock()
		return err
	case sessionClosing:
		wait := s.closeDone
		s.stateMu.Unlock()
		<-wait
		s.stateMu.Lock()
		err := s.finalErr
		s.stateMu.Unlock()
		return err
	}
	s.state = sessionClosing
	s.stateMu.Unlock()

	s.callMu.Lock()
	if s.handle != 0 {
		s.table.Functions().Destroy(s.handle)
		s.handle = 0
	}
	s.callMu.Unlock()

	s.stateMu.Lock()
	s.callbackGate = false
	s.stateMu.Unlock()

	s.callbackWG.Wait()
	native.ClearCallback(s.gen)

	s.stateMu.Lock()
	cause := s.fault
	settleErr := cause
	if settleErr == nil {
		settleErr = ErrClosed
	}
	for id, op := range s.pending {
		delete(s.pending, id)
		op.settle(AsyncResult{}, false, settleErr)
	}
	s.early = nil
	close(s.events)
	s.finalErr = cause
	s.state = sessionClosed
	close(s.done)
	close(s.closeDone)
	s.stateMu.Unlock()
	return cause
}

// Done is closed after Close finished its cleanup. It does not report task
// completion and does not close on a fault.
func (s *Session) Done() <-chan struct{} {
	if s == nil || s.done == nil {
		return closedSignal
	}
	return s.done
}

// Fault is closed on the first fault, before Close. It stays open on a normal
// close.
func (s *Session) Fault() <-chan struct{} {
	if s == nil || s.faultCh == nil {
		return closedSignal
	}
	return s.faultCh
}

// Err returns the first fault, or the final Close error after Done is closed.
func (s *Session) Err() error {
	if s == nil || s.done == nil {
		return ErrClosed
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.state == sessionClosed {
		return s.finalErr
	}
	return s.fault
}

// LostEvents reports events dropped on the binding side. It is stable after
// Done.
func (s *Session) LostEvents() uint64 {
	if s == nil {
		return 0
	}
	return s.lost.Load()
}

// Events returns the single-consumer event channel. Buffered events remain
// readable after Close closes the channel.
func (s *Session) Events() <-chan Event {
	if s == nil || s.eventCh == nil {
		return closedSignalEvents
	}
	return s.eventCh
}

func (s *Session) isClosed() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.state == sessionClosed
}

func (s *Session) currentFault() error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.fault
}

func (s *Session) lifecycleErr() error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.state != sessionOpen {
		return ErrClosed
	}
	return s.fault
}

func (s *Session) withHandle(validate func() error, fn func(handle uintptr) error) error {
	if s == nil || s.done == nil {
		return ErrClosed
	}
	s.callMu.Lock()
	defer s.callMu.Unlock()
	if err := s.lifecycleErr(); err != nil {
		return err
	}
	if validate != nil {
		if err := validate(); err != nil {
			return err
		}
	}
	if err := s.lifecycleErr(); err != nil {
		return err
	}
	if s.handle == 0 {
		return ErrClosed
	}
	return fn(s.handle)
}
