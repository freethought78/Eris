package main

import "testing"

// A share is only in the room whose call its sharer is in, ends with
// leaving that call, and counts as streaming (no self-update meanwhile).
func TestShareFollowsTheCall(t *testing.T) {
	s, m, _ := chatStore(t)
	h := newHub(s)
	room := int64(1)
	c := &client{send: make(chan []byte, 64), mem: m}
	h.share(c, inMsg{On: true, Kind: "screen", RoomID: room})
	if len(h.shares) != 0 {
		t.Fatal("shared without being in the call")
	}
	h.setVoice(m, room)
	h.share(c, inMsg{On: true, Kind: "bogus", RoomID: room})
	if len(h.shares) != 0 {
		t.Fatal("an unknown kind was taken")
	}
	h.share(c, inMsg{On: true, Kind: "window", RoomID: room})
	if h.shares[m.ID].Kind != "window" || h.liveCount() != 1 {
		t.Fatalf("not shared: %v", h.shares)
	}
	h.setVoice(m, 0)
	if len(h.shares) != 0 {
		t.Fatal("the share outlived its call")
	}
}
