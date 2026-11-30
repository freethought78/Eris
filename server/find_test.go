package main

import (
	"testing"
	"time"
)

func TestPinsAndSearch(t *testing.T) {
	s, owner, other := chatStore(t)
	rooms, _ := s.Rooms(owner)
	lobby := rooms[0].ID
	a, _ := s.AddMessage(owner, lobby, "The **game** starts at nine", nil, 0)
	s.AddMessage(other, lobby, "see you then", nil, 0)
	secret, _ := s.CreateRoom(owner, RoomSettings{Name: "secret", Private: "list"})
	s.AddMessage(owner, secret, "the game plan", nil, 0)

	if _, err := s.Pin(other, a.ID, true); err == nil {
		t.Fatal("a member without manage messages pinned in the Lobby")
	}
	if _, err := s.Pin(owner, a.ID, true); err != nil {
		t.Fatal(err)
	}
	pins, _ := s.Pins(lobby)
	if len(pins) != 1 || pins[0].ID != a.ID || pins[0].Pinned == 0 {
		t.Fatalf("pins: %+v", pins)
	}
	s.Pin(owner, a.ID, false)
	if pins, _ = s.Pins(lobby); len(pins) != 0 {
		t.Fatalf("the pin stayed: %+v", pins)
	}

	if got, _ := s.Search(owner, "GAME", 0, 50); len(got) != 2 {
		t.Fatalf("the owner should find 2: %+v", got)
	}
	if got, _ := s.Search(other, "game", 0, 50); len(got) != 1 || got[0].RoomID != lobby {
		t.Fatalf("a private room's message reached someone not on its list: %+v", got)
	}
	if got, _ := s.Search(owner, "game nine", 0, 50); len(got) != 1 {
		t.Fatalf("all words should match: %+v", got)
	}
	if got, _ := s.Search(owner, "other", 0, 50); len(got) != 1 {
		t.Fatalf("searching by name: %+v", got)
	}
	if got, _ := s.Search(owner, "from:other", 0, 50); len(got) != 1 || got[0].Member != "Other" {
		t.Fatalf("from: %+v", got)
	}
	if got, _ := s.Search(owner, "game before:2000-01-01", 0, 50); len(got) != 0 {
		t.Fatalf("before: %+v", got)
	}
	if got, _ := s.Search(owner, "game on:"+time.Now().Format("2006-01-02"), 0, 50); len(got) != 2 {
		t.Fatalf("on: %+v", got)
	}
	if got, _ := s.Search(owner, "%", 0, 50); len(got) != 0 {
		t.Fatalf("%% should be literal: %+v", got)
	}
}
