package main

import (
	"net/http/httptest"
	"testing"
)

// Idle is shown as Away while every device of a member is idle, and leaves
// nothing behind however a device goes (DESIGN.md 16.48).
func TestIdle(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	_, alex := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Alex", "owner_code": store.Settings().OwnerCode})
	_, friend := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Friend"})
	tok := alex["token"].(string)
	id := alex["member"].(map[string]any)["id"].(float64)
	watch := dial(t, srv, friend["token"].(string))
	watch.next("hello")
	// see: the next thing everyone hears about Alex.
	see := func(when string, online, idle bool, status string) {
		t.Helper()
		for {
			p := watch.next("presence")
			m := p["member"].(map[string]any)
			if m["id"].(float64) != id {
				continue
			}
			if p["online"] != online || p["idle"] != idle || m["status"] != status {
				t.Fatalf("%s: online %v, idle %v, status %v; want %v, %v, %v", when, p["online"], p["idle"], m["status"], online, idle, status)
			}
			return
		}
	}
	open := func() *wsc { c := dial(t, srv, tok); c.next("hello"); return c }
	idle := func(c *wsc, on bool) { c.send(map[string]any{"type": "idle", "on": on}) }

	pc := open()
	see("opened", true, false, "online")
	idle(pc, true)
	see("idle", true, true, "online")
	late := dial(t, srv, friend["token"].(string)) // someone who arrives now sees it too
	for _, v := range late.next("hello")["members"].([]any) {
		if m := v.(map[string]any); m["id"].(float64) == id && m["idle"] != true {
			t.Fatalf("hello while idle: %v", m)
		}
	}
	idle(pc, false)
	see("back", true, false, "online")

	// Restarted (or dropped) while idle: back without anyone undoing anything.
	idle(pc, true)
	see("idle again", true, true, "online")
	pc.conn.CloseNow()
	see("closed while idle", false, false, "online")
	pc = open()
	see("opened again", true, false, "online")

	// Two devices: Away only while both are idle.
	second := open()
	idle(second, true) // (no change: the first is in use)
	idle(pc, true)
	see("both idle", true, true, "online")
	idle(pc, false)
	see("one in use", true, false, "online")
	pc.conn.CloseNow()
	see("the one in use closed, an idle one left", true, true, "online")
	pc = open()
	see("a device opened beside an idle one", true, false, "online")

	// A chosen status isn't touched, and being invisible gives nothing away.
	idle(pc, true)
	see("idle before choosing", true, true, "online")
	for _, st := range []string{"busy", "dnd", "away"} {
		pc.send(map[string]any{"type": "status", "text": st})
		see("chose "+st, true, false, st)
	}
	pc.send(map[string]any{"type": "status", "text": "invisible"})
	see("invisible", false, false, "invisible")
	idle(pc, false) // (nobody hears about an invisible member)
	idle(pc, true)
	pc.send(map[string]any{"type": "status", "text": "online"})
	see("online again, still idle", true, true, "online")
	if m, _ := store.ByID(int64(id)); m.Status != "online" {
		t.Fatalf("stored: %s", m.Status)
	}
}

// Those left on Away by older apps are Online again, once, at the server's
// first start on this version; an Away chosen after that stays. The database
// is opened as a server does: 0.22.0 passed a test that called the change by
// itself, while a real start never came to it.
func TestAwayOffOnce(t *testing.T) {
	dir := t.TempDir()
	var id int64
	start := func(do func(*Store)) {
		t.Helper()
		s, _, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		do(s)
		if err := s.db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	want := func(s *Store, when, status string) {
		t.Helper()
		if m, _ := s.ByID(id); m.Status != status {
			t.Fatalf("%s: %s, want %s", when, m.Status, status)
		}
	}
	start(func(s *Store) { // a server from before: members, rooms and tables there, this change never made
		m, _, err := s.Join("Alex", s.Settings().OwnerCode, "")
		if err != nil {
			t.Fatal(err)
		}
		id = m.ID
		_ = s.SetStatus(id, "away")
		if _, err := s.db.Exec(`DELETE FROM done_once WHERE name LIKE 'away-off%'`); err != nil {
			t.Fatal(err)
		}
	})
	start(func(s *Store) {
		want(s, "first start", "online")
		_ = s.SetStatus(id, "away")
	})
	start(func(s *Store) { want(s, "later start, Away chosen", "away") })
}
