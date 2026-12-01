package main

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/freethought78/eris/helper/internal/sig"
)

// TestLineTest runs the line test between two connections on this PC, the
// sender's line held to a set speed, with a receiver that counts as the
// app's LineTest does (app/src/lib/upfront.js).
func TestLineTest(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a few seconds")
	}
	for _, kbps := range []int{5000, 20000} {
		sendAPI, _, err := sig.NewAPI(sig.Options{NetProfile: "kbps=" + itoa(kbps) + ",delay=20ms"})
		if err != nil {
			t.Fatal(err)
		}
		recvAPI, _, err := sig.NewAPI(sig.Options{})
		if err != nil {
			t.Fatal(err)
		}
		a, _ := sendAPI.NewPeerConnection(webrtc.Configuration{})
		b, _ := recvAPI.NewPeerConnection(webrtc.Configuration{})
		f, m := false, uint16(0)
		dcB, err := b.CreateDataChannel("eris-probe", &webrtc.DataChannelInit{Ordered: &f, MaxRetransmits: &m})
		if err != nil {
			t.Fatal(err)
		}
		probe := make(chan *webrtc.DataChannel, 1)
		replies := make(chan []byte, 4)
		a.OnDataChannel(func(dc *webrtc.DataChannel) {
			dc.OnOpen(func() { probe <- dc })
			dc.OnMessage(func(m webrtc.DataChannelMessage) { replies <- m.Data })
		})
		// The receiver, as upfront.js counts.
		var t0, last time.Time
		bins := map[int]int{}
		var n, bytes int
		var quiet *time.Timer
		answered := false
		var mu sync.Mutex
		finish := func() {
			mu.Lock()
			defer mu.Unlock()
			if answered || n == 0 {
				return
			}
			answered = true
			peak := 0
			for i := 0; i < 40; i++ {
				peak = max(peak, bins[i]+bins[i+1]+bins[i+2]+bins[i+3])
			}
			ms := float64(last.Sub(t0).Milliseconds())
			out, _ := json.Marshal(lineResult{Kbps: float64(peak*8) / 200, Avg: float64(bytes*8) / ms, N: n, MS: ms})
			for range 3 {
				_ = dcB.Send(out)
			}
		}
		dcB.OnMessage(func(msg webrtc.DataChannelMessage) {
			now := time.Now()
			d := msg.Data
			if d[0] == 2 {
				finish()
				return
			}
			if quiet != nil {
				quiet.Stop()
			}
			quiet = time.AfterFunc(700*time.Millisecond, func() { finish() })
			mu.Lock()
			defer mu.Unlock()
			if n == 0 {
				t0 = now
			}
			n++
			bytes += len(d)
			last = now
			bins[int(now.Sub(t0)/(50*time.Millisecond))] += len(d)
		})
		offer, _ := b.CreateOffer(nil)
		g := webrtc.GatheringCompletePromise(b)
		_ = b.SetLocalDescription(offer)
		<-g
		_ = a.SetRemoteDescription(*b.LocalDescription())
		ans, _ := a.CreateAnswer(nil)
		g = webrtc.GatheringCompletePromise(a)
		_ = a.SetLocalDescription(ans)
		<-g
		_ = b.SetRemoteDescription(*a.LocalDescription())
		var dc *webrtc.DataChannel
		select {
		case dc = <-probe:
		case <-time.After(10 * time.Second):
			t.Fatal("no channel")
		}
		start := time.Now()
		res, err := lineTest(dc, replies)
		took := time.Since(start)
		a.Close()
		b.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("line %d kbps: measured %.0f kbps (avg %.0f), %d packets, test took %v", kbps, res.Kbps, res.Avg, res.N, took.Round(time.Millisecond))
		if res.Kbps < 0.75*float64(kbps) || res.Kbps > 1.15*float64(kbps) {
			t.Errorf("line %d kbps measured as %.0f", kbps, res.Kbps)
		}
		if took > 2500*time.Millisecond {
			t.Errorf("the test took %v", took)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
