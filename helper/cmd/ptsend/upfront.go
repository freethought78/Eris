package main

// Settings worked out up front (DESIGN.md 15.7): when the first person
// connects to a peer-to-peer share, the line between the two PCs is tested
// once (lineTest, about a second and a half over that very connection,
// before any picture goes to them), and the picture's size, frame rate and
// bitrate are worked out from it and from what both PCs report (upfront).
// They then stay as they are for as long as anyone watches: nothing is
// changed mid-stream. When everyone has left, the next first watcher gets a
// fresh test.
//
// The equation, in order:
//
//	F  = min(sharer's capture rate, watcher's screen refresh)         frame rate
//	B  = u * L - sound        L: the line test's speed, u = 0.5       bitrate ceiling
//	     (a frame of B/F bits leaves a line of L in u/F seconds:
//	     with u = 0.5, half a frame's time, so frames never queue)
//	Hc = min(captured height, watcher's screen (in the captured shape),
//	     1080 if either end codes on the processor, 720 if the watcher
//	     decodes on a processor of fewer than 4 cores,
//	     what the encoder makes in half a frame's time)
//	size = the biggest picture <= Hc with B/(W*H*F) >= 0.05 bits a pixel
//	       (cleaner than any bigger one at that bitrate); none at F:
//	       30 fps, then the smallest
//	bitrate = min(B, 0.1 * W*H*F)  (past 0.1 bits a pixel more doesn't show,
//	          and fewer bits leave the line sooner)
//
// Anything set by hand (Settings, "Your stream") is used as it is.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	upUse     = 0.5  // the share of the line the picture may use
	upMinBPP  = 0.05 // the least a picture size needs to look clean
	upGoodBPP = 0.1  // past this, more bits don't show
	upMaxKbps = 60000
	upNoLine  = 8000 // the bitrate ceiling when the line test didn't answer
	lineFor   = 1500 * time.Millisecond
)

// viewerSpecs is what the watcher's app reports with its offer.
type viewerSpecs struct {
	W     int     `json:"w"` // their screen, in device pixels
	H     int     `json:"h"`
	Hz    float64 `json:"hz"`    // their screen's refresh (0: unknown)
	HW    *bool   `json:"hw"`    // H.264 decoded by their graphics card (nil: unknown)
	Cores int     `json:"cores"` // their processor's cores
	// What they're already receiving from other shares they watch (kbps):
	// the line test measures what's left beside it.
	Busy float64 `json:"busy"`
}

// upAllShares: watching several shares, all of them together use at most
// this much of the line (each share alone uses upUse of what's left).
const upAllShares = 0.75

// lineResult is the watcher's account of the line test.
type lineResult struct {
	Kbps float64 `json:"kbps"` // the fastest 200 ms: what the line carries
	Avg  float64 `json:"avg"`  // over the whole test
	Lost float64 `json:"lost"` // share of the test's packets lost
	N    int     `json:"n"`
	MS   float64 `json:"ms"`
}

type upInputs struct {
	CapW, CapH, CapFPS    int
	HWEnc                 bool
	EncMs                 float64 // the encoder's time a frame at EncH lines (0: unknown)
	EncH                  int
	View                  viewerSpecs
	LineKbps              float64 // 0: unknown
	SoundKbps             int
	MaxKbps               int
	FixH, FixKbps, FixFPS int
}

type upChoice struct {
	Rung   lkRung
	FPS    int
	Kbps   int
	LineMs float64 // an average frame's time on the line
	Why    []string
}

// upfront works out the stream's settings (see the top).
func upfront(in upInputs) upChoice {
	var c upChoice
	why := func(f string, a ...any) { c.Why = append(c.Why, fmt.Sprintf(f, a...)) }
	shape := func(h int) lkRung { // h lines, the captured shape
		if h <= 0 || h >= in.CapH {
			return lkRung{in.CapW &^ 1, in.CapH &^ 1}
		}
		return lkRung{(in.CapW*h/in.CapH + 1) &^ 1, h &^ 1}
	}

	// Frame rate: what both screens show.
	f := max(in.CapFPS, 1)
	if in.View.Hz >= 20 && int(math.Round(in.View.Hz)) < f {
		f = int(math.Round(in.View.Hz))
		why("%d fps: their screen shows %.0f a second", f, in.View.Hz)
	} else {
		why("%d fps: the capture rate", f)
	}
	if in.FixFPS > 0 {
		f = in.FixFPS
		why("%d fps: set by hand", f)
	}

	// Bitrate ceiling: half the line, less the game's sound.
	maxK := in.MaxKbps
	if maxK <= 0 {
		maxK = upMaxKbps
	}
	b := float64(upNoLine)
	if in.LineKbps > 0 {
		b = upUse*in.LineKbps - float64(in.SoundKbps)
		why("the line carries %.1f Mbps: up to %.1f Mbps for the picture", in.LineKbps/1000, b/1000)
		if busy := in.View.Busy; busy > 0 {
			// The line test ran beside the shares they already watch: with
			// them, keep everything within upAllShares of the whole line.
			if all := upAllShares*(in.LineKbps+busy) - busy - float64(in.SoundKbps); all < b {
				b = all
				why("they already receive %.1f Mbps from other shares: up to %.1f Mbps, so all of them stay within %.0f%% of the line", busy/1000, max(b, 500)/1000, 100*upAllShares)
			}
		}
	} else {
		why("no line test: up to %.1f Mbps", b/1000)
	}
	b = min(max(b, 500), float64(maxK))
	if in.FixKbps > 0 {
		b = float64(in.FixKbps)
		why("%.1f Mbps: set by hand", b/1000)
	}

	// The tallest picture both ends handle well.
	hc := in.CapH
	if in.View.H > 0 && in.View.W > 0 {
		fit := min(in.View.H, in.View.W*in.CapH/max(in.CapW, 1))
		if fit < hc {
			hc = fit
			why("at most %d lines: their screen", hc)
		}
	}
	if !in.HWEnc && hc > 1080 {
		hc = 1080
		why("at most 1080 lines: this PC encodes on the processor")
	}
	if in.View.HW != nil && !*in.View.HW {
		lim := 1080
		if in.View.Cores > 0 && in.View.Cores < 4 {
			lim = 720
		}
		if hc > lim {
			hc = lim
			why("at most %d lines: their PC decodes on the processor", lim)
		}
	}
	if in.EncMs > 0 && in.EncH > 0 {
		// Encoding time grows with the pixels: keep it within half a frame.
		budget := 500 / float64(f)
		lim := int(float64(in.EncH) * math.Sqrt(budget/in.EncMs))
		if lim < hc {
			hc = max(lim, 360)
			why("at most %d lines: the encoder takes %.1f ms a frame at %d", hc, in.EncMs, in.EncH)
		}
	}

	var rs []lkRung
	if in.FixH > 0 {
		rs = []lkRung{shape(in.FixH)}
	} else {
		rs = append(rs, shape(hc))
		for _, h := range []int{1440, 1080, 900, 720, 540, 360} {
			if h < rs[len(rs)-1].H {
				rs = append(rs, shape(h))
			}
		}
	}
	fs := []int{f}
	if f > 30 && in.FixFPS == 0 {
		fs = append(fs, 30)
	}
	picked := false
	for _, ff := range fs {
		for _, r := range rs {
			if b*1000/float64(r.W*r.H*ff) >= upMinBPP {
				c.Rung, c.FPS, picked = r, ff, true
				break
			}
		}
		if picked {
			break
		}
	}
	if !picked {
		c.Rung, c.FPS = rs[len(rs)-1], fs[len(fs)-1]
	}
	if c.FPS != f {
		why("%d fps: the line is too slow for a clean picture at %d", c.FPS, f)
	}

	k := b
	if in.FixKbps == 0 {
		k = min(b, upGoodBPP*float64(c.Rung.W*c.Rung.H*c.FPS)/1000)
	}
	c.Kbps = int(k)
	if in.LineKbps > 0 {
		c.LineMs = 1000 * k / (float64(c.FPS) * in.LineKbps)
	}
	why("%dx%d at %d fps, %.1f Mbps (%.2f bits a pixel)", c.Rung.W, c.Rung.H, c.FPS, k/1000, k*1000/float64(c.Rung.W*c.Rung.H*c.FPS))
	return c
}

// lineTest sends as much as the line takes for lineFor on the watcher's
// eris-probe channel (unordered, never resent), then asks for their count.
// What's queued is kept to about 150 ms of what the line has been taking,
// so the test ends soon after it stops sending.
func lineTest(dc *webrtc.DataChannel, replies <-chan []byte) (lineResult, error) {
	var res lineResult
	low := make(chan struct{}, 1)
	dc.SetBufferedAmountLowThreshold(64 << 10)
	dc.OnBufferedAmountLow(func() {
		select {
		case low <- struct{}{}:
		default:
		}
	})
	buf := make([]byte, 1100)
	start := time.Now()
	var seq uint32
	var sent uint64
	limit := uint64(256 << 10)
	lastLook, lastGone := start, uint64(0)
	for time.Since(start) < lineFor {
		queued := dc.BufferedAmount()
		if now := time.Now(); now.Sub(lastLook) >= 100*time.Millisecond {
			gone := sent - queued // on the line (or given up on)
			rate := float64(gone-lastGone) / now.Sub(lastLook).Seconds()
			limit = max(64<<10, uint64(rate*0.15))
			lastLook, lastGone = now, gone
		}
		if queued > limit {
			select {
			case <-low:
			case <-time.After(2 * time.Millisecond):
			}
			continue
		}
		buf[0] = 1
		binary.BigEndian.PutUint32(buf[1:], seq)
		binary.BigEndian.PutUint64(buf[5:], math.Float64bits(float64(time.Since(start).Microseconds())/1000))
		if err := dc.Send(buf); err != nil {
			return res, err
		}
		seq++
		sent += uint64(len(buf))
	}
	// What's still queued goes first (briefly), then "done", three times
	// apart (any one may be lost; the watcher also answers after 0.7 s of
	// quiet).
	for end := time.Now().Add(400 * time.Millisecond); dc.BufferedAmount() > 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	done := []byte{2, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(done[1:], seq)
	for range 3 {
		_ = dc.Send(done)
		time.Sleep(40 * time.Millisecond)
	}
	select {
	case b := <-replies:
		if err := json.Unmarshal(b, &res); err != nil {
			return res, err
		}
		return res, nil
	case <-time.After(3 * time.Second):
		return res, errors.New("the watcher didn't answer")
	}
}

// pairRTT is the connection's round trip, ms (0: unknown).
func pairRTT(pc *webrtc.PeerConnection) float64 {
	for _, s := range pc.GetStats() {
		if cp, ok := s.(webrtc.ICECandidatePairStats); ok && cp.Nominated && cp.CurrentRoundTripTime > 0 {
			return cp.CurrentRoundTripTime * 1000
		}
	}
	return 0
}

// plannedLine: the line rate the settings are worked out from. A test that
// lost much of what it sent (over 10%) overflowed somewhere on the way, and
// its fastest moment isn't what the line keeps carrying: then its average
// is used instead (Skipzzz, 2026-12-08: 75% lost, the fastest 200 ms said
// 33 Mbps, and 16.5 Mbps froze the picture again and again).
func plannedLine(r lineResult) (kbps float64, why string) {
	if r.Lost > 0.1 && r.Avg > 0 && r.Avg < r.Kbps {
		return r.Avg, fmt.Sprintf("%.0f%% of the test lost: planned on its average", 100*r.Lost)
	}
	return r.Kbps, ""
}
