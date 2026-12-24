package rtpconn

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/jech/galene/group"
	"github.com/jech/galene/stats"
)

var _ stats.Statable = (*webClient)(nil)
var _ stats.Statable = (*WhipClient)(nil)

// TestWhipStats sends audio to a WHIP client, and checks that it appears
// in the statistics.
func TestWhipStats(t *testing.T) {
	const name = "whip-stats-test"
	oldDirectory := group.Directory
	group.Directory = t.TempDir()
	defer func() { group.Directory = oldDirectory }()
	err := os.WriteFile(
		filepath.Join(group.Directory, name+".json"), []byte("{}"), 0600,
	)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err = group.Add(name, nil)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	defer group.Delete(name)

	c := NewWhipClient(group.Get(name), "whip-id", "", nil)
	// bypass permission checks
	c.Init("whip", []string{"system"})
	_, err = group.AddClient(name, c, group.ClientCredentials{})
	if err != nil {
		t.Fatalf("AddClient: %v", err)
	}
	defer c.Close()

	cs := c.GetStats()
	if cs.Id != "whip-id" || len(cs.Up) != 0 || len(cs.Down) != 0 {
		t.Errorf("Unexpected stats before connecting: %+v", cs)
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("NewPeerConnection: %v", err)
	}
	defer pc.Close()

	track, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus},
		"audio", "stream",
	)
	if err != nil {
		t.Fatalf("NewTrackLocalStaticSample: %v", err)
	}
	_, err = pc.AddTrack(track)
	if err != nil {
		t.Fatalf("AddTrack: %v", err)
	}

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	err = pc.SetLocalDescription(offer)
	if err != nil {
		t.Fatalf("SetLocalDescription: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	select {
	case <-gathered:
	case <-ctx.Done():
		t.Fatal("Timeout gathering candidates")
	}

	answer, err := c.NewConnection(ctx, []byte(pc.LocalDescription().SDP))
	if err != nil {
		t.Fatalf("NewConnection: %v", err)
	}
	err = pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  string(answer),
	})
	if err != nil {
		t.Fatalf("SetRemoteDescription: %v", err)
	}

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("Timeout, last stats: %+v", c.GetStats())
		}
		err := track.WriteSample(media.Sample{
			Data:     make([]byte, 160),
			Duration: 20 * time.Millisecond,
		})
		if err != nil {
			t.Fatalf("WriteSample: %v", err)
		}

		cs = c.GetStats()
		if len(cs.Up) == 1 && len(cs.Up[0].Tracks) == 1 &&
			cs.Up[0].Tracks[0].Bitrate > 0 {
			break
		}
	}

	if cs.Id != "whip-id" || cs.Up[0].Id != "whip-id" || len(cs.Down) != 0 {
		t.Errorf("Unexpected stats: %+v", cs)
	}
	if loss := cs.Up[0].Tracks[0].Loss; loss < 0 || loss > 1 {
		t.Errorf("Unexpected loss: %v", loss)
	}

	if tr := cs.Up[0].Tracks[0]; tr.PacketsReceived == 0 ||
		tr.PacketsExpected < tr.PacketsReceived {
		t.Errorf("Unexpected packet counts: %v expected, %v received",
			tr.PacketsExpected, tr.PacketsReceived)
	}

	err = c.Close()
	if err != nil {
		t.Errorf("Close: %v", err)
	}
	if cs := c.GetStats(); len(cs.Up) != 0 {
		t.Errorf("Unexpected stats after close: %+v", cs)
	}
}
