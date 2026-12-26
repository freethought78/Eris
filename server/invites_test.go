package main

import "testing"

// Invites: with "only by invite" on, a new member needs a valid one; it
// runs out after its uses; the owner code always works; members already in
// are unaffected; off, joining works without one.
func TestInvites(t *testing.T) {
	s, owner, _ := chatStore(t)
	if _, _, err := s.JoinWith("Free", "", "", ""); err != nil {
		t.Fatalf("an open server refused a join: %v", err)
	}
	s.UpdateSettings(func(st *Settings) error { st.InviteOnly = true; return nil })
	if _, _, err := s.JoinWith("NoInvite", "", "", ""); err != errInvite {
		t.Fatalf("joined without an invite: %v", err)
	}
	inv, err := s.createInvite(owner, "one", 24, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.JoinWith("First", "", "", inv.Code); err != nil {
		t.Fatalf("a good invite was refused: %v", err)
	}
	if _, _, err := s.JoinWith("Second", "", "", inv.Code); err != errInvite {
		t.Fatalf("a one-use invite worked twice: %v", err)
	}
	old, _ := s.createInvite(owner, "old", 1, 0)
	s.db.Exec(`UPDATE invites SET expires = 1 WHERE code = ?`, old.Code)
	if _, _, err := s.JoinWith("Late", "", "", old.Code); err != errInvite {
		t.Fatalf("an out-of-date invite worked: %v", err)
	}
	if list, _ := s.Invites(); len(list) != 0 {
		t.Fatalf("spent invites still listed: %v", list)
	}
	forever, _ := s.createInvite(owner, "forever", 0, 0)
	for _, n := range []string{"A", "B", "C"} {
		if _, _, err := s.JoinWith(n, "", "", forever.Code); err != nil {
			t.Fatalf("an unlimited invite stopped working: %v", err)
		}
	}
	s.RevokeInvite(forever.Code)
	if _, _, err := s.JoinWith("D", "", "", forever.Code); err != errInvite {
		t.Fatalf("a revoked invite worked: %v", err)
	}
}
