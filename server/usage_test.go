package main

import (
	"testing"
	"time"
)

// Usage adds up within a day, keeps the day's peak, and starts a new row
// the next day.
func TestUsage(t *testing.T) {
	s, _, _ := chatStore(t)
	day := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	s.use.messages.Add(3)
	s.use.fileUp.Add(1000)
	s.use.voiceMin.Add(5)
	s.use.peak.Store(4)
	s.flushUsage(day)
	s.use.messages.Add(2)
	s.use.fileDown.Add(500)
	s.use.peak.Store(2)
	s.flushUsage(day.Add(time.Hour))
	s.use.messages.Add(1)
	s.flushUsage(day.Add(24 * time.Hour))
	got, err := s.Usage(30)
	if err != nil || len(got) != 2 {
		t.Fatalf("days: %v %v", got, err)
	}
	if d := got[1]; d.Day != "2026-12-06" || d.Messages != 5 || d.FileUp != 1000 || d.FileDown != 500 || d.VoiceMin != 5 || d.PeakOnline != 4 {
		t.Fatalf("the first day: %+v", d)
	}
	if got[0].Day != "2026-12-07" || got[0].Messages != 1 {
		t.Fatalf("the next day: %+v", got[0])
	}
}
