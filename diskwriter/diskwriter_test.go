package diskwriter

import (
	"bytes"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"github.com/jech/samplebuilder"

	"github.com/jech/galene/conn"
	"github.com/jech/galene/packetcache"
	"github.com/jech/galene/rtptime"
)

func TestSanitise(t *testing.T) {
	tests := []struct{ a, b string }{
		{"Alas", "Alas"},
		{", poor Horatio", ", poor Horatio"},
		{"I/knew\\him/well", "I-slash-knew-backslash-him-slash-well"},
	}

	for _, tt := range tests {
		c := sanitise(tt.a)
		if c != tt.b {
			t.Errorf("sanitise(%v): got %v, expected %v",
				tt.a, c, tt.b)
		}
	}
}

type cachedOpusTrack struct {
	conn.UpTrack
	cache *packetcache.Cache
}

func (t *cachedOpusTrack) Codec() webrtc.RTPCodecCapability {
	return webrtc.RTPCodecCapability{
		MimeType:  webrtc.MimeTypeOpus,
		ClockRate: 48000,
	}
}

func (t *cachedOpusTrack) GetPacket(seqno uint16, buf []byte, _ bool) uint16 {
	return t.cache.Get(seqno, buf)
}

type recordedSamples [][]byte

func (s *recordedSamples) Write(_ bool, _ int64, data []byte) (int, error) {
	*s = append(*s, data)
	return len(data), nil
}

func (*recordedSamples) Close() error { return nil }

func TestWriteRecoversCachedOpusSample(t *testing.T) {
	remote := &cachedOpusTrack{cache: packetcache.New(8)}
	var samples recordedSamples
	track := &diskTrack{
		remote: remote,
		conn:   &diskConn{},
		writer: &samples,
		builder: samplebuilder.New(
			audioMaxLate, &codecs.OpusPacket{}, remote.Codec().ClockRate,
		),
		origin: some(0),
	}

	payloads := [][]byte{
		{0xf8, 0xff, 0xfe},
		{0xf8, 0xff, 0xfd},
		{0xf8, 0xff, 0xfc},
	}
	for i, payload := range payloads {
		p := rtp.Packet{
			Header: rtp.Header{
				Version:        2,
				Marker:         true,
				SequenceNumber: uint16(10 + i),
				Timestamp:      uint32(960 * i),
			},
			Payload: payload,
		}
		buf, err := p.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			// The middle packet reaches the recorder only via the cache.
			remote.cache.Store(p.SequenceNumber, p.Timestamp, false, p.Marker, buf)
			continue
		}
		if _, err := track.Write(buf); err != nil {
			t.Fatal(err)
		}
	}

	if len(samples) != len(payloads) {
		t.Fatalf("recorded %d samples, want %d", len(samples), len(payloads))
	}
	for i, want := range payloads {
		got := samples[i]
		if len(got) != len(want) {
			t.Errorf("sample %d: got %d bytes, want %d", i, len(got), len(want))
		} else if !bytes.Equal(got, want) {
			t.Errorf("sample %d: got %x, want %x", i, got, want)
		}
	}
}

func TestAdjustOriginLocalNow(t *testing.T) {
	now := time.Now()

	c := &diskConn{
		tracks: []*diskTrack{
			{},
		},
	}
	for _, t := range c.tracks {
		t.conn = c
	}
	c.tracks[0].setOrigin(132, now, 100)

	if !c.originLocal.Equal(now) {
		t.Errorf("Expected %v, got %v", now, c.originLocal)
	}

	if c.originRemote != 0 {
		t.Errorf("Expected 0, got %v", c.originRemote)
	}

	if c.tracks[0].origin != some(132) {
		t.Errorf("Expected 132, got %v", value(c.tracks[0].origin))
	}
}

func TestAdjustOriginLocalEarlier(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-time.Second)

	c := &diskConn{
		originLocal: earlier,
		tracks: []*diskTrack{
			{},
		},
	}
	for _, t := range c.tracks {
		t.conn = c
	}
	c.tracks[0].setOrigin(132, now, 100)

	if !c.originLocal.Equal(earlier) {
		t.Errorf("Expected %v, got %v", earlier, c.originLocal)
	}

	if c.originRemote != 0 {
		t.Errorf("Expected 0, got %v", c.originRemote)
	}

	if c.tracks[0].origin != some(32) {
		t.Errorf("Expected 32, got %v", value(c.tracks[0].origin))
	}
}

func TestAdjustOriginLocalLater(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Second)

	c := &diskConn{
		originLocal: later,
		tracks: []*diskTrack{
			{},
		},
	}
	for _, t := range c.tracks {
		t.conn = c
	}
	c.tracks[0].setOrigin(32, now, 100)

	if !c.originLocal.Equal(later) {
		t.Errorf("Expected %v, got %v", later, c.originLocal)
	}

	if c.originRemote != 0 {
		t.Errorf("Expected 0, got %v", c.originRemote)
	}

	if c.tracks[0].origin != some(132) {
		t.Errorf("Expected 132, got %v", value(c.tracks[0].origin))
	}
}

func TestAdjustOriginRemote(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-time.Second)

	c := &diskConn{
		tracks: []*diskTrack{
			{
				remoteNTP: rtptime.TimeToNTP(earlier),
				remoteRTP: 32,
			},
		},
	}
	for _, t := range c.tracks {
		t.conn = c
	}
	c.tracks[0].setOrigin(132, now, 100)

	if !c.originLocal.Equal(now) {
		t.Errorf("Expected %v, got %v", now, c.originLocal)
	}

	d := now.Sub(rtptime.NTPToTime(c.originRemote))
	if d < -time.Millisecond || d > time.Millisecond {
		t.Errorf("Expected %v, got %v (delta %v)",
			rtptime.TimeToNTP(now),
			c.originRemote, d)
	}

	if c.tracks[0].origin != some(132) {
		t.Errorf("Expected 132, got %v", value(c.tracks[0].origin))
	}
}

func TestAdjustOriginLocalRemote(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-time.Second)

	c := &diskConn{
		tracks: []*diskTrack{
			{},
		},
	}
	for _, t := range c.tracks {
		t.conn = c
	}
	c.tracks[0].setOrigin(132, now, 100)

	c.tracks[0].setTimeOffset(rtptime.TimeToNTP(earlier), 32, 100)

	c.tracks[0].setOrigin(132, now, 100)

	if !c.originLocal.Equal(now) {
		t.Errorf("Expected %v, got %v", now, c.originLocal)
	}

	d := now.Sub(rtptime.NTPToTime(c.originRemote))
	if d < -time.Millisecond || d > time.Millisecond {
		t.Errorf("Expected %v, got %v (delta %v)",
			rtptime.TimeToNTP(now),
			c.originRemote, d)
	}

	if c.tracks[0].origin != some(132) {
		t.Errorf("Expected 132, got %v", value(c.tracks[0].origin))
	}
}
