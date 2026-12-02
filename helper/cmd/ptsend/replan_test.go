package main

import "testing"

// A watch-only share is worked out again when someone starts or stops
// watching (DESIGN.md 16.2): the tested line is shared by all watching;
// never while someone plays.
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
	// Someone plays: held, whoever comes.
	p.players["9"] = &lkPlayer{}
	p.direct["2"] = &lkDirect{viewer: true, open: true}
	p.direct["3"] = &lkDirect{viewer: true, open: true}
	p.replan("while playing")
	if p.lockKbps != first.Kbps {
		t.Fatalf("changed while someone plays: %d (three watching would be %d)", p.lockKbps, three)
	}
}
