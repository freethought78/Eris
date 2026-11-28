package main

import (
	"testing"
	"time"
)

func TestRepliesAndReactions(t *testing.T) {
	s, owner, other := chatStore(t)
	rooms, _ := s.Rooms(owner)
	lobby := rooms[0].ID
	first, err := s.AddMessage(owner, lobby, "what time tonight?", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := s.AddMessage(other, lobby, "eight", nil, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Reply == nil || reply.Reply.Member != "Owner" || reply.Reply.Text != "what time tonight?" {
		t.Fatalf("the reply's quote: %+v", reply.Reply)
	}
	games, _ := s.CreateRoom(Member{Role: "owner"}, RoomSettings{Name: "games"})
	if _, err := s.AddMessage(other, games, "elsewhere", nil, first.ID); err == nil {
		t.Fatal("a reply to another room's message was accepted")
	}

	if _, _, err := s.React(other, first.ID, "👍", true); err != nil {
		t.Fatal(err)
	}
	s.React(owner, first.ID, "👍", true)
	room, rs, err := s.React(owner, first.ID, "🎉", true)
	if err != nil || room != lobby || len(rs) != 2 || len(rs[0].Members) != 2 || rs[0].Emoji != "👍" {
		t.Fatalf("reactions: %v %+v", err, rs)
	}
	_, rs, _ = s.React(owner, first.ID, "🎉", false)
	if len(rs) != 1 {
		t.Fatalf("taking a reaction back: %+v", rs)
	}
	if _, _, err := s.React(owner, first.ID, "this is not an emoji at all", true); err == nil {
		t.Fatal("a long reaction was accepted")
	}
	hist, _ := s.History(lobby, 0, 10)
	if len(hist) != 2 || len(hist[0].Reactions) != 1 || hist[1].Reply == nil {
		t.Fatalf("history carries reactions and quotes: %+v", hist)
	}
	if _, err := s.DeleteMessage(owner, first.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM reactions`).Scan(&n)
	if n != 0 {
		t.Fatal("a deleted message's reactions stayed")
	}
}

func TestDirectMessages(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	dm, err := s.OpenDM(other, third.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.OpenDM(third, other.ID); again != dm {
		t.Fatal("the same two members got a second direct message room")
	}
	if _, err := s.OpenDM(other, other.ID); err == nil {
		t.Fatal("a direct message with yourself")
	}
	if s.CanAccess(owner, dm) {
		t.Fatal("the owner can read others' direct messages")
	}
	if _, err := s.AddMessage(owner, dm, "peeking", nil, 0); err == nil {
		t.Fatal("the owner wrote in others' direct messages")
	}
	if _, err := s.AddMessage(other, dm, "hi", nil, 0); err != nil {
		t.Fatal(err)
	}
	see := func(m Member) (dms int, with int64) {
		rooms, _ := s.Rooms(m)
		for _, r := range rooms {
			if r.Private == "dm" {
				dms++
				with = r.With
			}
		}
		return
	}
	if n, with := see(other); n != 1 || with != third.ID {
		t.Fatalf("other sees %d direct messages, with %d", n, with)
	}
	if n, _ := see(owner); n != 0 {
		t.Fatal("the owner sees others' direct messages in the rooms list")
	}
	if err := s.UpdateRoom(dm, RoomSettings{Name: "mine now"}); err == nil {
		t.Fatal("a direct message was changed like a room")
	}
}

func TestRoomOwnersAndVanishing(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	// A member makes a members-list room: they own it, it vanishes when empty, they're on its list.
	id, err := s.CreateRoom(other, RoomSettings{Name: "game night", Private: "list"})
	if err != nil {
		t.Fatal(err)
	}
	see := func(m Member) *Room {
		rooms, _ := s.Rooms(m)
		for i := range rooms {
			if rooms[i].ID == id {
				return &rooms[i]
			}
		}
		return nil
	}
	r := see(other)
	if r == nil || r.Owner != other.ID || !r.Temporary || len(r.Allowed) != 1 {
		t.Fatalf("the maker's view: %+v", r)
	}
	if see(third) != nil {
		t.Fatal("a members-list room is shown to someone not on it")
	}
	if see(owner) == nil {
		t.Fatal("the server's owner can't see it")
	}
	if !s.canChangeRoom(other, id) || s.canChangeRoom(third, id) || !s.canChangeRoom(owner, id) {
		t.Fatal("who may change the room")
	}
	// The owner's rooms don't vanish unless asked.
	keep, _ := s.CreateRoom(owner, RoomSettings{Name: "keeps"})
	if r := func() *Room {
		rooms, _ := s.Rooms(owner)
		for i := range rooms {
			if rooms[i].ID == keep {
				return &rooms[i]
			}
		}
		return nil
	}(); r == nil || r.Temporary {
		t.Fatal("an owner's room vanishes by default")
	}
	// Empty for the grace time: gone. In use: kept.
	h := newHub(s)
	busy, _ := s.CreateRoom(other, RoomSettings{Name: "busy"})
	h.voice[third.ID] = busy
	go h.sweepRooms(120 * time.Millisecond)
	time.Sleep(600 * time.Millisecond)
	close(h.done)
	if s.roomExists(id) {
		t.Fatal("an empty vanishing room stayed")
	}
	if !s.roomExists(busy) || !s.roomExists(keep) {
		t.Fatal("a room in use (or not vanishing) went")
	}
}
