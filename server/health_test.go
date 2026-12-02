package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The daily self-check (DESIGN.md 16.12): a name that doesn't lead here, an
// old backup; each problem posted once in the report room, as the server,
// and once more when it's fixed; nothing while all is well.
func TestDailyCheckReports(t *testing.T) {
	s, _, _ := chatStore(t)
	hub := newHub(s)
	room := int64(1)
	if err := s.UpdateSettings(func(st *Settings) error { st.ReportRoom = room; return nil }); err != nil {
		t.Fatal(err)
	}
	dir := s.dir
	h := newHealth(hub, s, dir, "name.invalid", nil)
	msgs := func() []Message {
		m, err := s.History(room, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	os.WriteFile(filepath.Join(dir, "backup-stamp"), nil, 0o600)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(dir, "backup-stamp"), old, old)

	r := h.run()
	keys := map[string]bool{}
	for _, p := range r.Problems {
		keys[p.Key] = true
	}
	if !keys["name"] || !keys["backup"] {
		t.Fatalf("problems: %+v", r.Problems)
	}
	m := msgs()
	if len(m) != 1 || !strings.Contains(m[0].Text, "name.invalid doesn't lead anywhere") || !strings.Contains(m[0].Text, "backup is") {
		t.Fatalf("report: %+v", m)
	}
	poster, _ := s.ByID(m[0].MemberID)
	if poster.Name != "Eris server" {
		t.Fatalf("posted by %q", poster.Name)
	}
	h.run() // the same problems: nothing new
	if n := len(msgs()); n != 1 {
		t.Fatalf("posted again: %d messages", n)
	}
	// Fixed: a fresh backup, and no name to check.
	os.Chtimes(filepath.Join(dir, "backup-stamp"), time.Now(), time.Now())
	h.public = ""
	h.run()
	m = msgs()
	if len(m) != 2 || strings.Count(m[len(m)-1].Text, "✅ Fixed") != 2 {
		t.Fatalf("fixed report: %+v", m)
	}
	h.run()
	if n := len(msgs()); n != 2 {
		t.Fatalf("posted while all is well: %d messages", n)
	}
	// After a restart it remembers what it posted.
	h2 := newHealth(hub, s, dir, "", nil)
	h2.run()
	if n := len(msgs()); n != 2 {
		t.Fatalf("posted again after a restart: %d messages", n)
	}
}

// A free No-IP name: a reminder from day 23 after the owner confirmed it,
// once a day; none before.
func TestNoIPReminder(t *testing.T) {
	s, _, _ := chatStore(t)
	h := newHealth(newHub(s), s, s.dir, "ft.zapto.org", nil)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local)
	if r := h.reminder(now); !strings.Contains(r, "mark the date") {
		t.Fatalf("never confirmed: %q", r)
	}
	for _, c := range []struct {
		confirmed, want string
	}{{"2026-12-20", ""}, {"2026-12-07", "Time to confirm ft.zapto.org"}, {"2026-11-29", "deletes it after 14 more"}} {
		s.UpdateSettings(func(st *Settings) error { st.NameConfirmed = c.confirmed; return nil })
		r := h.reminder(now)
		if (c.want == "" && r != "") || !strings.Contains(r, c.want) {
			t.Fatalf("confirmed %s: %q", c.confirmed, r)
		}
	}
	if isNoIP("eris.example.com") || newHealth(newHub(s), s, s.dir, "1.2.3.4", nil).reminder(now) != "" {
		t.Fatal("a reminder for a name that isn't No-IP's")
	}
}
