package main

import "testing"

// A watch-only share is worked out again when someone starts or stops
// watching (DESIGN.md 16.2): the tested line is shared by all who get it from
// here, players too (16.27).
func TestReplanSharesTheLine(t *testing.T) {
	yes := true
	in := upInputs{CapW: 2560, CapH: 1440, CapFPS: 60, HWEnc: true, LineKbps: 20000,
		View: viewerSpecs{W: 1920, H: 1080, Hz: 60, HW: &yes}}
	first := upfront(in)
	p := &lkPub{p2p: true, locked: true, planIn: in, planLine: 20000, players: map[string]*lkPlayer{},
		lockH: first.Rung.H, lockKbps: first.Kbps, lockFPS: first.FPS, direct: map[string]*lkDirect{"1": {viewer: true, open: true}}}
	p.replan("test")
	if p.lockKbps != first.Kbps {
		t.Fatalf("one watcher: %d kbps, first plan %d", p.lockKbps, first.Kbps)
	}
	p.direct["2"] = &lkDirect{viewer: true, open: true}
	p.direct["3"] = &lkDirect{viewer: true, open: true}
	p.replan("two more")
	if p.lockKbps >= first.Kbps || p.lockKbps > 20000/3 {
		t.Fatalf("three watchers: %d kbps (one: %d)", p.lockKbps, first.Kbps)
	}
	three := p.lockKbps
	delete(p.direct, "3")
	delete(p.direct, "2")
	p.replan("back to one")
	if p.lockKbps != first.Kbps {
		t.Fatalf("back to one: %d kbps, want %d", p.lockKbps, first.Kbps)
	}
	// Someone plays: nothing changes for them, also not while the watchers
	// are moved to those who pass it on; another player shares the line
	// (DESIGN.md 16.27), and it's as before when they've gone.
	want := func(why string, kbps int) {
		t.Helper()
		p.replan(why)
		if p.lockKbps != kbps {
			t.Fatalf("%s: %d kbps, want %d", why, p.lockKbps, kbps)
		}
	}
	p.direct["2"] = &lkDirect{viewer: true, open: true}
	p.direct["3"] = &lkDirect{viewer: true, open: true}
	want("three watch", three)
	p.players["1"] = &lkPlayer{}
	want("one of them plays", three)
	delete(p.direct, "2")
	delete(p.direct, "3")
	want("the others are moved off", three)
	p.players["2"] = &lkPlayer{} // (not connected straight yet)
	want("another is handed a controller", three)
	p.direct["2"] = &lkDirect{viewer: true, open: true}
	want("a second player, whom the smaller picture fits too", three)
	delete(p.players, "2")
	delete(p.direct, "2")
	want("the second has gone", first.Kbps)
	p.players["2"], p.direct["2"] = &lkPlayer{}, &lkDirect{viewer: true, open: true}
	p.replan("a second player again")
	if p.lockKbps >= first.Kbps || p.lockKbps > 20000/2 {
		t.Fatalf("two players: %d kbps (one: %d)", p.lockKbps, first.Kbps)
	}
}

// A watcher who connects while the first one's line is tested gets the
// picture at once but no re-plan (none before the first plan): once the
// tested watcher gets it too, the line is shared by both (2026-12-08: two
// watchers got 10.8 Mbps each on a 21.8 Mbps upload for five minutes).
func TestReplanAfterTheTest(t *testing.T) {
	yes := true
	in := upInputs{CapW: 2560, CapH: 1440, CapFPS: 60, HWEnc: true, LineKbps: 20000,
		View: viewerSpecs{W: 1920, H: 1080, Hz: 60, HW: &yes}}
	first := upfront(in)
	tested := &lkDirect{who: "8", viewer: true}
	p := &lkPub{p2p: true, locked: true, planIn: in, planLine: 20000, players: map[string]*lkPlayer{},
		lockH: first.Rung.H, lockKbps: first.Kbps, lockFPS: first.FPS,
		direct: map[string]*lkDirect{"8": tested, "5": {who: "5", viewer: true, open: true}}}
	if n := p.openViewers(tested); n != 1 {
		t.Fatalf("watching besides the tested one: %d, want 1", n)
	}
	tested.open = true
	p.replan("8 started watching")
	if p.lockKbps >= first.Kbps || p.lockKbps > 20000/2 {
		t.Fatalf("two watching after the test: %d kbps each (one alone: %d)", p.lockKbps, first.Kbps)
	}
}
