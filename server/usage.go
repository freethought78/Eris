package main

// Usage, for the owner (DESIGN.md 16.24, audit 4): what this server uses,
// day by day: messages, files sent up and fetched, voice minutes (people in
// calls, a minute at a time) and the most people online at once. Counted
// in memory and written once a minute: one small row a day, kept a year.

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type usageDay struct {
	Day        string `json:"day"` // YYYY-MM-DD (UTC)
	Messages   int64  `json:"messages"`
	FileUp     int64  `json:"file_up"`   // bytes
	FileDown   int64  `json:"file_down"` // bytes
	VoiceMin   int64  `json:"voice_min"` // person-minutes in calls
	PeakOnline int64  `json:"peak_online"`
}

type usageCounter struct {
	messages, fileUp, fileDown, voiceMin, peak atomic.Int64
	mu                                         sync.Mutex
}

func (s *Store) initUsage() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS usage (
		day TEXT PRIMARY KEY, messages INTEGER NOT NULL DEFAULT 0, file_up INTEGER NOT NULL DEFAULT 0,
		file_down INTEGER NOT NULL DEFAULT 0, voice_min INTEGER NOT NULL DEFAULT 0, peak_online INTEGER NOT NULL DEFAULT 0)`)
	return err
}

// flushUsage adds what was counted since the last flush to today's row.
func (s *Store) flushUsage(now time.Time) {
	u := &s.use
	u.mu.Lock()
	defer u.mu.Unlock()
	m, up, down, vm, peak := u.messages.Swap(0), u.fileUp.Swap(0), u.fileDown.Swap(0), u.voiceMin.Swap(0), u.peak.Swap(0)
	if m+up+down+vm+peak == 0 {
		return
	}
	day := now.UTC().Format("2006-01-02")
	s.db.Exec(`INSERT INTO usage (day, messages, file_up, file_down, voice_min, peak_online) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(day) DO UPDATE SET messages = messages + excluded.messages, file_up = file_up + excluded.file_up,
		file_down = file_down + excluded.file_down, voice_min = voice_min + excluded.voice_min,
		peak_online = MAX(peak_online, excluded.peak_online)`, day, m, up, down, vm, peak)
	s.db.Exec(`DELETE FROM usage WHERE day < ?`, now.UTC().AddDate(-1, 0, 0).Format("2006-01-02"))
}

// Usage: the last days, newest first.
func (s *Store) Usage(days int) ([]usageDay, error) {
	rows, err := s.db.Query(`SELECT day, messages, file_up, file_down, voice_min, peak_online FROM usage ORDER BY day DESC LIMIT ?`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []usageDay{}
	for rows.Next() {
		var d usageDay
		if rows.Scan(&d.Day, &d.Messages, &d.FileUp, &d.FileDown, &d.VoiceMin, &d.PeakOnline) == nil {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// countUsage: each minute, who's online and in calls; then written down.
func (h *Hub) countUsage() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-h.done:
			h.store.flushUsage(time.Now())
			return
		case now := <-t.C:
			h.mu.Lock()
			online, inCalls := int64(len(h.clients)), int64(len(h.voice))
			h.mu.Unlock()
			u := &h.store.use
			u.voiceMin.Add(inCalls)
			for {
				p := u.peak.Load()
				if online <= p || u.peak.CompareAndSwap(p, online) {
					break
				}
			}
			h.store.flushUsage(now)
		}
	}
}

// countingWriter counts what a file download sends.
type countingWriter struct {
	http.ResponseWriter
	n int64
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.n += int64(n)
	return n, err
}
