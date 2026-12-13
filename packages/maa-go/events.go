package maa

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
)

// Event is one callback message. JSON is an independent snapshot that the
// caller may keep and modify. Sequence numbers delivery attempts and may have
// gaps after dropped events.
type Event struct {
	MessageID MessageID
	JSON      json.RawMessage
	Sequence  uint64
}

var closedSignalEvents = func() chan Event {
	ch := make(chan Event)
	close(ch)
	return ch
}()

type completion struct {
	id      AsyncID
	what    string
	ok      bool
	details json.RawMessage
}

func (c completion) result() (AsyncResult, error) {
	result := AsyncResult{ID: c.id, What: c.what, OK: c.ok, Details: c.details}
	if c.ok {
		return result, nil
	}
	return result, fmt.Errorf("maa: async call %d (%s) reported ret=false: %w", c.id, c.what, ErrRejected)
}

func parseAsyncCallInfo(raw []byte) (completion, bool) {
	var envelope struct {
		What    string          `json:"what"`
		ID      *int32          `json:"async_call_id"`
		Details json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.ID == nil || len(envelope.Details) == 0 {
		return completion{}, false
	}
	var details struct {
		Ret *bool `json:"ret"`
	}
	if err := json.Unmarshal(envelope.Details, &details); err != nil || details.Ret == nil {
		return completion{}, false
	}
	return completion{
		id:      AsyncID(*envelope.ID),
		what:    envelope.What,
		ok:      *details.Ret,
		details: bytes.Clone(envelope.Details),
	}, true
}

func (s *Session) deliver(msg int32, detailsJSON *byte) {
	admitted := false
	func() {
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		if !s.callbackGate {
			if s.state != sessionClosed {
				s.lost.Add(1)
			}
			return
		}
		s.callbackWG.Add(1)
		admitted = true
	}()
	if !admitted {
		return
	}
	defer s.callbackWG.Done()
	defer func() {
		if r := recover(); r != nil {
			s.lost.Add(1)
			s.recordFault(MessageID(msg), nil,
				fmt.Errorf("maa: panic while delivering callback message %d: %v: %w", msg, r, ErrProtocol))
		}
	}()

	sequence := s.seq.Add(1)
	if detailsJSON == nil {
		s.lost.Add(1)
		s.recordFault(MessageID(msg), nil,
			fmt.Errorf("maa: callback message %d carried a null details pointer: %w", msg, ErrProtocol))
		return
	}
	raw, ok := native.CopyBounded(detailsJSON, s.limit.MaxEventBytes)
	if !ok {
		s.lost.Add(1)
		s.recordFault(MessageID(msg), nil,
			fmt.Errorf("maa: callback message %d has no NUL within %d bytes: %w", msg, s.limit.MaxEventBytes, ErrEventOverflow))
		return
	}

	var comp completion
	parsed := true
	if MessageID(msg) == MessageAsyncCallInfo {
		comp, parsed = parseAsyncCallInfo(raw)
		if !parsed {
			s.recordFault(MessageID(msg), raw,
				fmt.Errorf("maa: AsyncCallInfo message cannot be parsed: %w", ErrProtocol))
		}
	}

	var prefix []byte
	if MessageID(msg) == MessageAsyncCallInfo && parsed {
		prefix = clonePrefix(raw)
	}
	overflow := false
	func() {
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		if MessageID(msg) == MessageAsyncCallInfo && parsed && s.fault == nil {
			if err := s.settleAsyncLocked(comp); err != nil {
				s.faultLocked(err, MessageID(msg), prefix)
			}
		}
		select {
		case s.events <- Event{MessageID: MessageID(msg), JSON: raw, Sequence: sequence}:
		default:
			overflow = true
		}
	}()
	if overflow {
		s.lost.Add(1)
		s.recordFault(MessageID(msg), raw,
			fmt.Errorf("maa: event queue is full, message %d dropped: %w", msg, ErrEventOverflow))
	}
}

func (s *Session) recordFault(msg MessageID, raw []byte, cause error) {
	prefix := clonePrefix(raw)
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.faultLocked(cause, msg, prefix)
}

func (s *Session) faultLocked(cause error, msg MessageID, prefix []byte) {
	if s.fault != nil {
		return
	}
	fault := &FaultError{MessageID: msg, Raw: prefix, Err: cause}
	s.fault = fault
	close(s.faultCh)
	for id, op := range s.pending {
		delete(s.pending, id)
		op.settle(AsyncResult{}, false, fault)
	}
	s.early = nil
}

func (s *Session) settleAsyncLocked(comp completion) error {
	if op, ok := s.pending[comp.id]; ok {
		delete(s.pending, comp.id)
		result, err := comp.result()
		op.settle(result, true, err)
		return nil
	}
	if s.submitting {
		if s.early != nil {
			return fmt.Errorf("maa: second early completion for id %d while id %d is held: %w",
				comp.id, s.early.id, ErrProtocol)
		}
		if comp.id <= s.watermark {
			return fmt.Errorf("maa: early completion id %d is not above watermark %d: %w",
				comp.id, s.watermark, ErrProtocol)
		}
		stored := comp
		s.early = &stored
		return nil
	}
	if s.state == sessionClosing || s.state == sessionClosed {
		return nil
	}
	return fmt.Errorf("maa: completion for unknown async id %d: %w", comp.id, ErrProtocol)
}

func clonePrefix(raw []byte) []byte {
	return bytes.Clone(raw[:min(len(raw), rawPrefixLimit)])
}
