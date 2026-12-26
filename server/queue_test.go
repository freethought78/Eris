package main

import (
	"slices"
	"strings"
	"testing"
)

func TestMicQueue(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	h := newHub(s)
	room, _ := s.CreateRoom(owner, RoomSettings{Name: "stage", MicQueue: true})
	cl := func(m Member) *client { return &client{mem: m, send: make(chan []byte, 64)} }
	co, ct, cown := cl(other), cl(third), cl(owner)
	if err := h.queueMsg(co, inMsg{Type: "queue-raise", RoomID: room}); err == nil {
		t.Fatal("a hand went up outside the call")
	}
	h.setVoice(other, room)
	h.setVoice(third, room)
	for _, c := range []*client{co, ct, co} {
		if err := h.queueMsg(c, inMsg{Type: "queue-raise", RoomID: room}); err != nil {
			t.Fatal(err)
		}
	}
	if q := h.queueOf(room); !slices.Equal(q, []int64{other.ID, third.ID}) {
		t.Fatalf("line: %v", q)
	}
	if err := h.queueMsg(ct, inMsg{Type: "queue-next", RoomID: room}); err == nil {
		t.Fatal("the second in line passed the turn on")
	}
	if err := h.queueMsg(co, inMsg{Type: "queue-next", RoomID: room}); err != nil {
		t.Fatal(err)
	}
	if q := h.queueOf(room); !slices.Equal(q, []int64{third.ID}) {
		t.Fatalf("after Done: %v", q)
	}
	// The room's owner takes people out; leaving the call does too.
	h.queueMsg(co, inMsg{Type: "queue-raise", RoomID: room})
	if err := h.queueMsg(cown, inMsg{Type: "queue-remove", RoomID: room, ID: other.ID}); err != nil {
		t.Fatal(err)
	}
	h.setVoice(third, 0)
	if q := h.queueOf(room); len(q) != 0 {
		t.Fatalf("after leaving: %v", q)
	}
	// A room that doesn't take turns has no line.
	plain, _ := s.CreateRoom(owner, RoomSettings{Name: "plain"})
	if err := h.queueMsg(co, inMsg{Type: "queue-raise", RoomID: plain}); err == nil {
		t.Fatal("a hand went up in a room that doesn't take turns")
	}
	if !s.micQueue(room) || s.micQueue(plain) {
		t.Fatal("the setting isn't kept")
	}
}

func TestMoveVoice(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	h := newHub(s)
	a, _ := s.CreateRoom(owner, RoomSettings{Name: "a"})
	b, _ := s.CreateRoom(owner, RoomSettings{Name: "b"})
	c := &client{mem: third, send: make(chan []byte, 8)}
	h.clients[third.ID] = map[*client]bool{c: true}
	h.setVoice(third, a)
	if err := h.moveVoice(other, third.ID, b); err == nil {
		t.Fatal("moved without Move members")
	}
	if err := h.moveVoice(owner, other.ID, b); err == nil {
		t.Fatal("moved someone not in a call")
	}
	if err := h.moveVoice(owner, third.ID, b); err != nil {
		t.Fatal(err)
	}
	told := ""
	for len(c.send) > 0 {
		told += string(<-c.send)
	}
	if !strings.Contains(told, `"voice-moved"`) || !strings.Contains(told, `"by":"Owner"`) {
		t.Fatalf("told: %s", told)
	}
	// Not into a room they can't go in.
	roles, _ := s.Roles()
	s.SetRoomPerms(owner, b, []RoomPerm{{Role: roles[0].ID, Deny: PermConnect}})
	if err := h.moveVoice(owner, third.ID, b); err == nil {
		t.Fatal("moved into a room they can't join the call of")
	}
	// A moderator with Move members, but not over the owner.
	mover, _ := s.SaveRole(owner, Role{Name: "Movers", Perms: PermMove})
	s.SetMemberRoles(owner, other.ID, []int64{mover.ID})
	other, _ = s.ByID(other.ID)
	h.setVoice(owner, a)
	if err := h.moveVoice(other, owner.ID, a); err == nil {
		t.Fatal("moved the owner")
	}
}

// PC sound (Dev Notes #220): the room's setting is kept and shown.
func TestPcSoundSetting(t *testing.T) {
	s, owner, other := chatStore(t)
	dj, _ := s.CreateRoom(owner, RoomSettings{Name: "dj", PcSound: true})
	shown := func() bool {
		rooms, _ := s.Rooms(other)
		for _, r := range rooms {
			if r.ID == dj {
				return r.PcSound
			}
		}
		return false
	}
	if !shown() {
		t.Fatal("the room doesn't say it allows PC sound")
	}
	if err := s.UpdateRoom(dj, RoomSettings{Name: "dj"}); err != nil || shown() {
		t.Fatalf("switching it off: %v", err)
	}
}
