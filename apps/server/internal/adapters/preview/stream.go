package preview

import (
	"encoding/binary"
	"io"
	"net"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func (s *previewSession) readVideoLoop(conn net.Conn) {
	if conn == nil {
		return
	}
	header := make([]byte, 12)
	for {
		if _, err := io.ReadFull(conn, header); err != nil {
			if !s.closed.Load() {
				if s.gateway.logger != nil {
					s.gateway.logger.Debug("preview video stream ended", "sessionId", s.id, "error", err.Error())
				}
				s.close()
			}
			return
		}
		if header[0]&sessionHeaderFlagMask != 0 {
			width := binary.BigEndian.Uint32(header[4:8])
			height := binary.BigEndian.Uint32(header[8:12])
			if width > 0 && height > 0 && width <= 0xffff && height <= 0xffff {
				s.setVideoSize(width, height)
				s.frames.resetForKeyframe()
				s.requestKeyframe()
			}
			continue
		}
		ptsFlags := binary.BigEndian.Uint64(header[0:8])
		size := binary.BigEndian.Uint32(header[8:12])
		if size == 0 || size > maxVideoPacketSize {
			if s.gateway.logger != nil {
				s.gateway.logger.Warn("preview video packet size invalid", "sessionId", s.id, "size", size)
			}
			s.close()
			return
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(conn, data); err != nil {
			if !s.closed.Load() {
				if s.gateway.logger != nil {
					s.gateway.logger.Debug("preview video packet read failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
			}
			return
		}
		if ptsFlags&packetFlagConfig != 0 {
			s.setVideoConfig(data)
			continue
		}
		keyframe := ptsFlags&packetFlagKeyFrame != 0
		if keyframe {
			data = s.withVideoConfig(data)
		}
		s.frames.push(videoFrame{data: data, key: keyframe}, s.requestKeyframe)
	}
}

func (s *previewSession) writeTrackLoop(track *webrtc.TrackLocalStaticSample) {
	select {
	case <-s.streamReady:
	case <-s.ctx.Done():
		return
	}
	if track == nil {
		return
	}
	s.frames.prepareStream(s.requestKeyframe)
	var lastWrite time.Time
	for {
		frame, ok := s.frames.pop(s.ctx.Done())
		if !ok {
			return
		}
		now := time.Now()
		duration := time.Second / 30
		if !lastWrite.IsZero() {
			duration = now.Sub(lastWrite)
			if duration < time.Millisecond {
				duration = time.Millisecond
			}
			if duration > 30*time.Second {
				duration = 30 * time.Second
			}
		}
		lastWrite = now
		if err := track.WriteSample(media.Sample{Data: frame.data, Duration: duration}); err != nil {
			if !s.closed.Load() {
				if s.gateway.logger != nil {
					s.gateway.logger.Debug("preview track write failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
			}
			return
		}
	}
}
