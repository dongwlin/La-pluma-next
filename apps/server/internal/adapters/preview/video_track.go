package preview

import (
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
)

const (
	videoTrackMTU       = 1200
	videoTrackClockRate = 90000
)

type videoTrack struct {
	track      *webrtc.TrackLocalStaticRTP
	packetizer rtp.Packetizer
	start      time.Time
	lastTicks  int64
}

func newVideoTrack() (*videoTrack, error) {
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH264, ClockRate: videoTrackClockRate,
	}, "video", "la-pluma-preview")
	if err != nil {
		return nil, err
	}
	return &videoTrack{
		track: track,
		packetizer: rtp.NewPacketizerWithOptions(
			videoTrackMTU, &codecs.H264Payloader{}, rtp.NewRandomSequencer(), videoTrackClockRate,
		),
		start: time.Now(),
	}, nil
}

func (t *videoTrack) Bind(ctx webrtc.TrackLocalContext) (webrtc.RTPCodecParameters, error) {
	return t.track.Bind(ctx)
}

func (t *videoTrack) Unbind(ctx webrtc.TrackLocalContext) error {
	return t.track.Unbind(ctx)
}

func (t *videoTrack) ID() string { return t.track.ID() }

func (t *videoTrack) RID() string { return t.track.RID() }

func (t *videoTrack) StreamID() string { return t.track.StreamID() }

func (t *videoTrack) Kind() webrtc.RTPCodecType { return t.track.Kind() }

func (t *videoTrack) writeFrame(data []byte, now time.Time) error {
	elapsed := now.Sub(t.start)
	if elapsed < 0 {
		elapsed = 0
	}
	ticks := int64((elapsed/time.Second)*videoTrackClockRate + (elapsed%time.Second)*videoTrackClockRate/time.Second)
	if ticks <= t.lastTicks {
		ticks = t.lastTicks + 1
	}
	t.lastTicks = ticks
	timestamp := uint32(ticks)
	packets := t.packetizer.Packetize(data, 0)
	for _, packet := range packets {
		packet.Header.Timestamp = timestamp
		if err := t.track.WriteRTP(packet); err != nil {
			return err
		}
	}
	return nil
}
