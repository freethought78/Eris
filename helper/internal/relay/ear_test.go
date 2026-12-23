package relay

import (
	"math/rand"
	"testing"
	"time"
)

// feed gives an ear a second of reports, ten of them, each packet late by
// late(t) ms besides the way there.
func feed(e *ear, from time.Time, secs float64, late func(t float64) float64) time.Time {
	for i := 0; i < int(secs*10); i++ {
		now := from.Add(time.Duration(i*100) * time.Millisecond)
		e.heard = time.Now()
		for j := 0; j < 20; j++ {
			e.add(now, 30+late(float64(i)/10))
		}
		e.recent = since(e.recent, now.Add(-80*time.Millisecond))
		e.usual = append(since(e.usual, now.Add(-10*time.Second)), sample{now, middle(e.recent)})
	}
	return from.Add(time.Duration(secs * float64(time.Second)))
}

// A line at rest doesn't look full, however shaky; one that fills does,
// within a few milliseconds of waiting, on a steady line and a shaky one.
func TestWaiting(t *testing.T) {
	for _, shake := range []float64{0, 3, 8} {
		rnd := rand.New(rand.NewSource(1))
		e := newEar()
		at := feed(e, time.Now(), 5, func(float64) float64 { return shake * rnd.NormFloat64() })
		if ms, ok := e.waiting(); !ok || ms > 3 {
			t.Errorf("at rest, shaking %v ms: %.1f ms of waiting (%v)", shake, ms, ok)
		}
		feed(e, at, 0.5, func(t float64) float64 { return 20*t + 6 + shake*rnd.NormFloat64() })
		if ms, _ := e.waiting(); ms < 6 {
			t.Errorf("filling, shaking %v ms: only %.1f ms of waiting", shake, ms)
		}
	}
	if _, ok := newEar().waiting(); ok {
		t.Error("news without any reports")
	}
}
