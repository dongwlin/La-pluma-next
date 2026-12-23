package maacore

import (
	"context"
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type Unavailable struct {
	events chan usecase.CoreEvent
	faults chan usecase.CoreFault
}

func NewUnavailable() *Unavailable {
	events := make(chan usecase.CoreEvent)
	close(events)
	return &Unavailable{events: events, faults: make(chan usecase.CoreFault)}
}

func (u *Unavailable) Available() bool {
	return false
}

func (u *Unavailable) State() usecase.CoreState {
	return usecase.CoreState{}
}

func (u *Unavailable) EnsureConnection(ctx context.Context, connection usecase.CoreConnection) error {
	return usecase.ErrCoreUnavailable
}

func (u *Unavailable) StartTask(ctx context.Context, taskType string, params json.RawMessage) error {
	return usecase.ErrCoreUnavailable
}

func (u *Unavailable) Stop(ctx context.Context) error {
	return usecase.ErrCoreUnavailable
}

func (u *Unavailable) WaitIdle(ctx context.Context) error {
	return usecase.ErrCoreUnavailable
}

func (u *Unavailable) Events() <-chan usecase.CoreEvent {
	return u.events
}

func (u *Unavailable) Faults() <-chan usecase.CoreFault {
	return u.faults
}

func (u *Unavailable) Close(ctx context.Context) error {
	return nil
}
