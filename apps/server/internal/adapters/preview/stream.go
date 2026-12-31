package preview

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

func (s *previewSession) readVideoLoop(conn net.Conn) error {
	if conn == nil {
		return nil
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
			return nil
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
		if size == 0 || int64(size) > int64(s.videoLimits.packetBytes) {
			return fmt.Errorf("preview video packet size invalid: size=%d limit=%d", size, s.videoLimits.packetBytes)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(conn, data); err != nil {
			if !s.closed.Load() {
				if s.gateway.logger != nil {
					s.gateway.logger.Debug("preview video packet read failed", "sessionId", s.id, "error", err.Error())
				}
				s.close()
			}
			return nil
		}
		if ptsFlags&packetFlagConfig != 0 {
			if err := s.setVideoConfig(data); err != nil {
				return err
			}
			continue
		}
		keyframe := ptsFlags&packetFlagKeyFrame != 0
		if keyframe {
			combined, err := s.withVideoConfig(data)
			if err != nil {
				return err
			}
			data = combined
		}
		s.frames.push(videoFrame{data: data, key: keyframe}, s.requestKeyframe)
	}
}

func (s *previewSession) writeTrackLoop(track *videoTrack) {
	select {
	case <-s.streamReady:
	case <-s.ctx.Done():
		return
	}
	if track == nil {
		return
	}
	s.frames.prepareStream(s.requestKeyframe)
	for {
		frame, ok := s.frames.pop(s.ctx.Done())
		if !ok {
			return
		}
		now := time.Now()
		if err := track.writeFrame(frame.data, now); err != nil {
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
