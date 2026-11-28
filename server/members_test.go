package main

import "testing"

func TestProfilesAndModeration(t *testing.T) {
	s, owner, other := chatStore(t)
	third, token3, _ := s.Join("Third", "", "")

	if err := s.SetStatus(other.ID, "busy"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(other.ID, "sleeping"); err == nil {
		t.Fatal("an unknown status was accepted")
	}
	if m, _ := s.ByID(other.ID); m.Status != "busy" {
		t.Fatalf("status: %q", m.Status)
	}

	png := []byte("\x89PNG\r\n\x1a\nnot really a picture")
	name, err := s.SetAvatar(other.ID, "image/png", png)
	if err != nil || name == "" {
		t.Fatal(name, err)
	}
	if _, err := s.SetAvatar(other.ID, "text/html", png); err == nil {
		t.Fatal("a web page was accepted as a picture")
	}
	if m, _ := s.ByID(other.ID); m.Avatar != name {
		t.Fatal("the avatar wasn't kept")
	}

	if _, err := s.SetRole(other, third.ID, "admin"); err == nil {
		t.Fatal("a member made someone an admin")
	}
	if m, err := s.SetRole(owner, other.ID, "admin"); err != nil || m.Role != "admin" {
		t.Fatal(m, err)
	}
	if _, err := s.SetRole(owner, owner.ID, "member"); err == nil {
		t.Fatal("the owner stopped being the owner")
	}

	admin, _ := s.ByID(other.ID)
	if _, err := s.Remove(admin, owner.ID, false); err == nil {
		t.Fatal("an admin removed the owner")
	}
	s.seen(third.ID, "203.0.113.7")
	if _, err := s.Remove(admin, third.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.ByToken(token3); ok {
		t.Fatal("a removed member's token still works")
	}
	if !s.banned("203.0.113.7") {
		t.Fatal("the ban didn't take")
	}
	members, _ := s.Members()
	for _, m := range members {
		if m.ID == third.ID {
			t.Fatal("a removed member is still listed")
		}
	}
	s.Unban("203.0.113.7")
	if s.banned("203.0.113.7") {
		t.Fatal("unban didn't take")
	}
	// This PC itself is never banned (the owner's own app connects from it).
	fourth, _, _ := s.Join("Fourth", "", "")
	s.seen(fourth.ID, "127.0.0.1")
	s.Remove(owner, fourth.ID, true)
	if s.banned("127.0.0.1") {
		t.Fatal("this PC was banned")
	}
}
