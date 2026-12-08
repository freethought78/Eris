package main

import (
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/freethought78/eris/helper/internal/sig"
)

// A frame goes out spread at the paced rate, to everyone; with frames
// waiting behind it, all at once.
func TestDirectPacing(t *testing.T) {
	track, err := webrtc.NewTrackLocalStaticRTP(sig.CallCodec, "video", "test")
	if err != nil {
		t.Fatal(err)
	}
	to := []*lkDirect{{video: track}, {video: track}}
	frame := make([]byte, 50000)
	copy(frame, []byte{0, 0, 0, 1, 0x65})
	for i := 5; i < len(frame); i++ {
		frame[i] = byte(i%250) + 1
	}
	run := func(frames int, kbps float64) time.Duration {
		d := &directPacer{pkt: rtp.NewPacketizer(directMTU, 0, 0, &codecs.H264Payloader{}, rtp.NewRandomSequencer(), 90000), q: make(chan directFrame, 8)}
		for range frames {
			d.send(media.Sample{Data: frame, Duration: time.Second / 120}, to, kbps)
		}
		close(d.q)
		start := time.Now()
		d.run()
		return time.Since(start)
	}
	// 2 x 50 kB at 20 Mbps: the last packet leaves about 40 ms in (one
	// packet's time short of the whole).
	if took := run(1, 20000); took < 35*time.Millisecond || took > 60*time.Millisecond {
		t.Errorf("one paced frame took %v, want about 40 ms", took)
	}
	if took := run(1, 0); took > 10*time.Millisecond {
		t.Errorf("an unpaced frame took %v", took)
	}
	// Three queued: the first two find more behind them and go at once.
	if took := run(3, 20000); took > 60*time.Millisecond {
		t.Errorf("three queued frames took %v: pacing built up a delay", took)
	}
}

func TestDirectPaceKbps(t *testing.T) {
	if k := directPaceKbps(0, 10000, 1); k != 0 {
		t.Errorf("no line test: %v, want 0 (no pacing)", k)
	}
	if k := directPaceKbps(22000, 10000, 1); k != 22000 {
		t.Errorf("one watcher: %v, want the line's 22000", k)
	}
	if k := directPaceKbps(22000, 10000, 3); k != 33000 {
		t.Errorf("three at 10 Mbps on a 22 Mbps test: %v, want 33000 (never slower than they come)", k)
	}
}
