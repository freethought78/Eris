package relay

import (
	"testing"
	"time"

	"github.com/pion/rtp"
)

// A share that begins long after the relay was made isn't taken for next to
// nothing (2026-12-23: the first picture crawled out over 15 s, and newcomers
// were taken on untested).
func TestRateFromTheStart(t *testing.T) {
	r := New(0)
	defer r.Close()
	r.mu.Lock()
	r.rateAt = time.Now().Add(-10 * time.Second)
	r.mu.Unlock()
	p := &rtp.Packet{Header: rtp.Header{Version: 2}, Payload: make([]byte, 1000)}
	rate := func() float64 { r.mu.Lock(); defer r.mu.Unlock(); return r.copyKbps }
	r.PushPacket(p, false)
	if k := rate(); k != 0 {
		t.Fatalf("after one packet: %.2f kbps, want none yet", k)
	}
	for end := time.Now().Add(1100 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
		r.PushPacket(p, false)
	}
	if k := rate(); k < 3000 {
		t.Fatalf("after a second of it: %.0f kbps", k)
	}
}

// Oversleeping (Windows) doesn't cost throughput: what two people need goes
// out in time (2026-12-23: they got 17 frames a second of 60).
func TestCatchesUp(t *testing.T) {
	next, sent, start := time.Now(), 0, time.Now()
	for time.Since(start) < 300*time.Millisecond {
		if from := time.Now().Add(-catchUp); next.Before(from) {
			next = from
		}
		if wait := time.Until(next); wait > 0 {
			time.Sleep(wait + 1500*time.Microsecond) // a coarse timer
		}
		next = next.Add(500 * time.Microsecond)
		sent++
	}
	if sent < 500 {
		t.Fatalf("%d of 600 packets in time", sent)
	}
}
