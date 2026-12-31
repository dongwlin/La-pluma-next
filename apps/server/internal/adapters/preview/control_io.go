package preview

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"time"
)

const (
	controlWriteTimeoutBase   = 2 * time.Second
	controlWriteTimeoutMax    = 10 * time.Second
	controlWriteChunkBytes    = 32 << 10
	controlWriteChunkDuration = time.Second
	clipboardAckTimeout       = 5 * time.Second
	clipboardPasteInjectGrace = 200 * time.Millisecond
	clipboardAckCapacity      = 8
	deviceMessageClipboard    = 0
	deviceMessageAckClipboard = 1
	deviceMessageUhidOutput   = 2
	deviceMessageMaxBytes     = 1 << 18
)

func controlWriteTimeout(messageSize int) time.Duration {
	if messageSize <= controlWriteChunkBytes {
		return controlWriteTimeoutBase
	}
	timeout := controlWriteTimeoutBase + time.Duration(messageSize/controlWriteChunkBytes)*controlWriteChunkDuration
	if timeout > controlWriteTimeoutMax {
		return controlWriteTimeoutMax
	}
	return timeout
}

func (s *previewSession) waitClipboardAck(sequence uint64) bool {
	timer := time.NewTimer(clipboardAckTimeout)
	defer timer.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return false
		case ack := <-s.clipboardAck:
			if ack == sequence {
				return true
			}
		case <-timer.C:
			if s.gateway.logger != nil {
				s.gateway.logger.Debug("preview clipboard ack timeout", "sessionId", s.id, "sequence", sequence)
			}
			return true
		}
	}
}

func (s *previewSession) pauseAfterClipboardPaste() bool {
	timer := time.NewTimer(clipboardPasteInjectGrace)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *previewSession) writeControlLoop(conn net.Conn) {
	if conn == nil {
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case message := <-s.controls.queue:
			_ = conn.SetWriteDeadline(time.Now().Add(controlWriteTimeout(len(message))))
			if _, err := conn.Write(message); err != nil {
				if s.gateway.logger != nil && s.ctx.Err() == nil {
					s.gateway.logger.Debug("preview control write failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
				return
			}
			if len(message) > 9 && message[0] == controlMessageSetClipboard && message[9] != 0 {
				if !s.waitClipboardAck(binary.BigEndian.Uint64(message[1:9])) || !s.pauseAfterClipboardPaste() {
					return
				}
			}
		}
	}
}

func (s *previewSession) drainControlLoop(conn net.Conn) {
	if conn == nil {
		return
	}
	reader := bufio.NewReader(conn)
	closeOnReadFailure := func() {
		if !s.closed.Load() {
			s.close()
		}
	}
	for {
		messageType, err := reader.ReadByte()
		if err != nil {
			closeOnReadFailure()
			return
		}
		switch messageType {
		case deviceMessageClipboard:
			var lengthBytes [4]byte
			if _, err := io.ReadFull(reader, lengthBytes[:]); err != nil {
				closeOnReadFailure()
				return
			}
			length := binary.BigEndian.Uint32(lengthBytes[:])
			if length > deviceMessageMaxBytes-5 {
				closeOnReadFailure()
				return
			}
			if _, err := io.CopyN(io.Discard, reader, int64(length)); err != nil {
				closeOnReadFailure()
				return
			}
		case deviceMessageAckClipboard:
			var sequenceBytes [8]byte
			if _, err := io.ReadFull(reader, sequenceBytes[:]); err != nil {
				closeOnReadFailure()
				return
			}
			select {
			case s.clipboardAck <- binary.BigEndian.Uint64(sequenceBytes[:]):
			default:
			}
		case deviceMessageUhidOutput:
			var header [4]byte
			if _, err := io.ReadFull(reader, header[:]); err != nil {
				closeOnReadFailure()
				return
			}
			if _, err := io.CopyN(io.Discard, reader, int64(binary.BigEndian.Uint16(header[2:4]))); err != nil {
				closeOnReadFailure()
				return
			}
		default:
			if s.gateway.logger != nil && !s.closed.Load() {
				s.gateway.logger.Debug("preview unknown device message", "sessionId", s.id, "type", messageType)
			}
			closeOnReadFailure()
			return
		}
	}
}
