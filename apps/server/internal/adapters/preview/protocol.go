package preview

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"sync"
	"unicode/utf8"
)

const (
	controlMessageInjectKeycode        = 0
	controlMessageInjectText           = 1
	controlMessageInjectTouch          = 2
	controlMessageSetClipboard         = 9
	controlMessageResetVideo           = 17
	injectTextMaxBytes                 = 300
	maxInjectTextInputBytes            = 16 << 10
	clipboardTextMaxBytes              = 262130
	maxInputMessageBytes               = 2 << 20
	frameQueueMaxFrames                = 4
	minVideoPacketBytes                = 4 << 20
	maxVideoPacketLimit                = 32 << 20
	maxVideoConfigSize                 = 512 << 10
	packetFlagConfig            uint64 = 1 << 62
	packetFlagKeyFrame          uint64 = 1 << 61
	sessionHeaderFlagMask              = 0x80
	controlQueueCapacity               = 128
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

func buildKeycodeMessage(action, keycode, repeat, meta int64) []byte {
	if action < 0 || action > 1 {
		return nil
	}
	if keycode < 0 || keycode > math.MaxUint32 || repeat < 0 || repeat > math.MaxUint32 || meta < 0 || meta > math.MaxUint32 {
		return nil
	}
	buffer := make([]byte, 14)
	buffer[0] = controlMessageInjectKeycode
	buffer[1] = byte(action)
	binary.BigEndian.PutUint32(buffer[2:6], uint32(keycode))
	binary.BigEndian.PutUint32(buffer[6:10], uint32(repeat))
	binary.BigEndian.PutUint32(buffer[10:14], uint32(meta))
	return buffer
}

func utf8PrefixLength(text string, limit int) int {
	if limit <= 0 {
		return 0
	}
	if len(text) <= limit {
		return len(text)
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

func isASCIIString(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] > 0x7f {
			return false
		}
	}
	return true
}

func buildInjectTextMessage(text string) []byte {
	if text == "" || len(text) > injectTextMaxBytes || !utf8.ValidString(text) || !isASCIIString(text) {
		return nil
	}
	buffer := make([]byte, 5+len(text))
	buffer[0] = controlMessageInjectText
	binary.BigEndian.PutUint32(buffer[1:5], uint32(len(text)))
	copy(buffer[5:], text)
	return buffer
}

func buildClipboardMessage(sequence uint64, paste bool, text string) []byte {
	if text == "" || !utf8.ValidString(text) {
		return nil
	}
	text = text[:utf8PrefixLength(text, clipboardTextMaxBytes)]
	if text == "" {
		return nil
	}
	buffer := make([]byte, 14+len(text))
	buffer[0] = controlMessageSetClipboard
	binary.BigEndian.PutUint64(buffer[1:9], sequence)
	if paste {
		buffer[9] = 1
	}
	binary.BigEndian.PutUint32(buffer[10:14], uint32(len(text)))
	copy(buffer[14:], text)
	return buffer
}

func buildTouchMessage(action int, x, y int, width, height uint16, pointerID uint64, released bool) []byte {
	if action < 0 || action > 3 || width == 0 || height == 0 {
		return nil
	}
	scrcpyAction := action
	if action == 3 {
		scrcpyAction = 1
	}
	buffer := make([]byte, 32)
	buffer[0] = controlMessageInjectTouch
	buffer[1] = byte(scrcpyAction)
	binary.BigEndian.PutUint64(buffer[2:10], pointerID)
	binary.BigEndian.PutUint32(buffer[10:14], uint32(int32(x)))
	binary.BigEndian.PutUint32(buffer[14:18], uint32(int32(y)))
	binary.BigEndian.PutUint16(buffer[18:20], width)
	binary.BigEndian.PutUint16(buffer[20:22], height)
	pressure := uint16(0xffff)
	if released {
		pressure = 0
	}
	binary.BigEndian.PutUint16(buffer[22:24], pressure)
	return buffer
}

func (s *previewSession) handleInputMessage(data []byte) {
	if len(data) == 0 || len(data) > maxInputMessageBytes {
		return
	}
	var envelope struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return
	}
	switch envelope.Type {
	case "touch":
		s.handleTouchInput(data)
	case "inject_keycode":
		s.handleKeycodeInput(data)
	case "inject_text":
		s.handleTextInput(data)
	case "set_clipboard":
		s.handleClipboardInput(data)
	case "request_keyframe":
		s.frames.resetForKeyframe()
		s.requestKeyframe()
	}
}

func isPositiveFinite(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

func (s *previewSession) handleTouchInput(data []byte) {
	var message struct {
		ID     int64   `json:"id"`
		Action int     `json:"action"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		W      float64 `json:"w"`
		H      float64 `json:"h"`
	}
	if json.Unmarshal(data, &message) != nil {
		return
	}
	if message.Action < 0 || message.Action > 3 {
		return
	}
	if math.IsNaN(message.X) || math.IsInf(message.X, 0) || math.IsNaN(message.Y) || math.IsInf(message.Y, 0) {
		return
	}
	width, height := s.videoSize()
	x, y := message.X, message.Y
	if isPositiveFinite(message.W) && isPositiveFinite(message.H) &&
		(math.Abs(message.W-float64(width)) > 0.5 || math.Abs(message.H-float64(height)) > 0.5) {
		x = x * float64(width) / message.W
		y = y * float64(height) / message.H
	}
	x = math.Max(0, math.Min(float64(width-1), x))
	y = math.Max(0, math.Min(float64(height-1), y))
	pointerID := uint64(0)
	if message.ID > 0 {
		pointerID = uint64(message.ID)
	}
	released := message.Action == 1 || message.Action == 3
	control := buildTouchMessage(message.Action, int(math.Round(x)), int(math.Round(y)), width, height, pointerID, released)
	if control != nil {
		s.controls.enqueue(control, message.Action == 2)
	}
}

func (s *previewSession) handleKeycodeInput(data []byte) {
	var message struct {
		Action  int64 `json:"action"`
		Keycode int64 `json:"keycode"`
		Repeat  int64 `json:"repeat"`
		Meta    int64 `json:"meta"`
	}
	if json.Unmarshal(data, &message) != nil {
		return
	}
	control := buildKeycodeMessage(message.Action, message.Keycode, message.Repeat, message.Meta)
	if control != nil {
		s.controls.enqueue(control, false)
	}
}

func (s *previewSession) handleTextInput(data []byte) {
	var message struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(data, &message) != nil || message.Text == "" {
		return
	}
	if len(message.Text) > maxInjectTextInputBytes || !isASCIIString(message.Text) {
		return
	}
	for text := message.Text; len(text) > 0; {
		end := len(text)
		if end > injectTextMaxBytes {
			end = injectTextMaxBytes
		}
		control := buildInjectTextMessage(text[:end])
		if control == nil || !s.controls.enqueue(control, false) {
			return
		}
		text = text[end:]
	}
}

func (s *previewSession) handleClipboardInput(data []byte) {
	var message struct {
		Text  string `json:"text"`
		Paste bool   `json:"paste"`
	}
	if json.Unmarshal(data, &message) != nil || message.Text == "" {
		return
	}
	control := buildClipboardMessage(s.clipboardSequence.Add(1), message.Paste, message.Text)
	if control != nil {
		s.controls.enqueue(control, false)
	}
}
