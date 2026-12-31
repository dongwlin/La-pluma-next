package preview

import (
	"sync"
)

const (
	controlMessageResetVideo        = 17
	frameQueueMaxFrames             = 4
	minVideoPacketBytes             = 4 << 20
	maxVideoPacketLimit             = 32 << 20
	maxVideoConfigSize              = 512 << 10
	packetFlagConfig         uint64 = 1 << 62
	packetFlagKeyFrame       uint64 = 1 << 61
	sessionHeaderFlagMask           = 0x80
	controlQueueCapacity            = 128
)

type videoFrame struct {
	data []byte
	key  bool
}

type videoFrameQueue struct {
	mu              sync.Mutex
	notify          chan struct{}
	frames          []videoFrame
	bytes           int
	maxBytes        int
	waitingKeyframe bool
	closed          bool
}

func newVideoFrameQueue(maxBytes int) *videoFrameQueue {
	return &videoFrameQueue{
		notify:          make(chan struct{}, 1),
		maxBytes:        maxBytes,
		waitingKeyframe: true,
	}
}

func (q *videoFrameQueue) wake() {
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

func (q *videoFrameQueue) clearLocked() {
	clear(q.frames)
	q.frames = q.frames[:0]
	q.bytes = 0
	q.waitingKeyframe = true
}

func (q *videoFrameQueue) push(frame videoFrame, requestKeyframe func()) bool {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	if frame.key {
		if len(frame.data) > q.maxBytes {
			q.clearLocked()
			q.mu.Unlock()
			if requestKeyframe != nil {
				requestKeyframe()
			}
			return false
		}
		q.clearLocked()
		q.frames = append(q.frames, frame)
		q.bytes = len(frame.data)
		q.waitingKeyframe = false
		q.mu.Unlock()
		q.wake()
		return true
	}
	if q.waitingKeyframe {
		q.mu.Unlock()
		if requestKeyframe != nil {
			requestKeyframe()
		}
		return false
	}
	if len(q.frames) >= frameQueueMaxFrames || q.bytes+len(frame.data) > q.maxBytes {
		q.clearLocked()
		q.mu.Unlock()
		if requestKeyframe != nil {
			requestKeyframe()
		}
		return false
	}
	q.frames = append(q.frames, frame)
	q.bytes += len(frame.data)
	q.mu.Unlock()
	q.wake()
	return true
}

func (q *videoFrameQueue) pop(done <-chan struct{}) (videoFrame, bool) {
	for {
		q.mu.Lock()
		if len(q.frames) > 0 {
			frame := q.frames[0]
			copy(q.frames, q.frames[1:])
			last := len(q.frames) - 1
			q.frames[last] = videoFrame{}
			q.frames = q.frames[:last]
			q.bytes -= len(frame.data)
			q.mu.Unlock()
			return frame, true
		}
		if q.closed {
			q.mu.Unlock()
			return videoFrame{}, false
		}
		q.mu.Unlock()
		select {
		case <-q.notify:
		case <-done:
			return videoFrame{}, false
		}
	}
}

func (q *videoFrameQueue) prepareStream(requestKeyframe func()) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	if len(q.frames) == 0 || !q.frames[0].key {
		q.clearLocked()
		q.mu.Unlock()
		if requestKeyframe != nil {
			requestKeyframe()
		}
		return
	}
	q.waitingKeyframe = false
	q.mu.Unlock()
}

func (q *videoFrameQueue) resetForKeyframe() {
	q.mu.Lock()
	q.clearLocked()
	q.mu.Unlock()
}

func (q *videoFrameQueue) close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.frames = nil
	q.bytes = 0
	q.mu.Unlock()
	q.wake()
}

type controlQueue struct {
	queue chan []byte
	done  <-chan struct{}
}

func newControlQueue(done <-chan struct{}) *controlQueue {
	return &controlQueue{queue: make(chan []byte, controlQueueCapacity), done: done}
}

func (q *controlQueue) enqueue(message []byte, droppable bool) bool {
	select {
	case q.queue <- message:
		return true
	default:
	}
	if droppable {
		return false
	}
	select {
	case q.queue <- message:
		return true
	case <-q.done:
		return false
	}
}
