package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func openStore(t *testing.T, dir string) (*Store, error) {
	t.Helper()
	s, _, err := Open(dir)
	return s, err
}

func one(t *testing.T, s *Store, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(q, err)
	}
	return n
}

// Members long gone: who is due, when, and what goes with them.
func TestClearOut(t *testing.T) {
	s, err := openStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	join := func(name, code string) Member {
		m, _, err := s.Join(name, "", code)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	owner := join("Owner", s.Settings().OwnerCode)
	admin, gone, new_ := join("Admin", ""), join("Gone", ""), join("New", "")
	if _, err := s.SetRole(owner, admin.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	admin, _ = s.ByID(admin.ID)
	now := time.Now()
	old := dayOf(now) - 400
	for _, m := range []Member{owner, admin, gone} {
		s.db.Exec(`UPDATE members SET last_day = ?, joined = ?, avatar = 'a.jpg' WHERE id = ?`, old, old*86400, m.ID)
	}
	if n := len(s.quiet(now, 9999)); n != 0 {
		t.Fatalf("off to begin with, but %d are due", n)
	}
	s.UpdateSettings(func(st *Settings) error { st.InactiveDays, st.InactiveSince = 365, dayOf(now); return nil })
	if len(s.quiet(now, 0)) != 0 {
		t.Fatal("somebody goes on the very day it's put on")
	}
	soon := s.quiet(now, clearNotice)
	if len(soon) != 1 || soon[0].ID != gone.ID || soon[0].Goes != dayOf(now)+clearNotice {
		t.Fatalf("named a week before: %+v", soon)
	}
	s.db.Exec(`INSERT INTO files (id, member_id, name, type, size, at, shelf) VALUES ('chat', ?, 'x', 'x', 7, 1, 0), ('kept', ?, 'x', 'x', 7, 1, 5)`, gone.ID, gone.ID)
	s.db.Exec(`INSERT INTO messages (room_id, member_id, text, at) VALUES (1, ?, 'still here', 1)`, gone.ID)
	if _, err := s.Clear(admin, gone.ID, now); err == nil {
		t.Fatal("cleared out before their day")
	}
	later := now.AddDate(0, 0, clearNotice)
	if _, err := s.Clear(new_, gone.ID, later); err == nil {
		t.Fatal("an ordinary member cleared someone out")
	}
	for _, m := range []Member{owner, new_, admin} {
		if _, err := s.Clear(owner, m.ID, later); err == nil {
			t.Fatal(m.Name, "was cleared out")
		}
	}
	if _, err := s.Clear(admin, gone.ID, later); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.ByID(gone.ID); ok {
		t.Fatal("still a member")
	}
	if one(t, s, `SELECT COUNT(*) FROM files WHERE id = 'chat'`) != 0 || one(t, s, `SELECT COUNT(*) FROM files WHERE id = 'kept'`) != 1 {
		t.Fatal("their chat files go, what's in Files stays")
	}
	if one(t, s, `SELECT COUNT(*) FROM messages WHERE member_id = ?`, gone.ID) != 1 {
		t.Fatal("what they wrote stays")
	}
}

// Private conversations go once nobody is left in them; two members can have
// the same picture.
func TestDepart(t *testing.T) {
	s, err := openStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := s.Join("A", "", s.Settings().OwnerCode)
	b, _, _ := s.Join("B", "", "")
	c, _, _ := s.Join("C", "", "")
	s.db.Exec(`INSERT INTO rooms (id, name, position, created, private) VALUES (50, 'direct message', 1, 1, 'dm')`)
	s.db.Exec(`INSERT INTO room_access (room_id, member_id) VALUES (50, ?), (50, ?)`, b.ID, c.ID)
	pic := filepath.Join(s.dir, "avatars", "same.jpg")
	os.WriteFile(pic, []byte("x"), 0o600)
	s.db.Exec(`UPDATE members SET avatar = 'same.jpg' WHERE id IN (?, ?)`, b.ID, c.ID)
	if err := s.depart(b.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pic); err != nil || !s.roomExists(50) {
		t.Fatal("C's picture and the conversation C is still in are gone")
	}
	if err := s.depart(c.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pic); err == nil || s.roomExists(50) {
		t.Fatal("nobody is left, but the picture or the conversation is still there")
	}
	_ = a
}

// Roles that could invite before there were limits keep having none.
func TestInviteLimitsMigrate(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if one(t, s, `SELECT invite_hours FROM roles WHERE everyone = 1`) != 24 || one(t, s, `SELECT invite_uses FROM roles WHERE everyone = 1`) != 1 {
		t.Fatal("a new server: everyone invites one person for a day")
	}
	for _, q := range []string{`ALTER TABLE roles DROP COLUMN invite_hours`, `ALTER TABLE roles DROP COLUMN invite_uses`,
		`UPDATE roles SET perms = perms & ~` + strconv.FormatInt(int64(PermInvite), 10),
		`INSERT INTO roles (name, perms, position) VALUES ('Hosts', ` + strconv.FormatInt(int64(PermInvite), 10) + `, 1)`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	s.db.Close()
	if s, err = openStore(t, dir); err != nil {
		t.Fatal(err)
	}
	var h, u int
	if err := s.db.QueryRow(`SELECT invite_hours, invite_uses FROM roles WHERE name = 'Hosts'`).Scan(&h, &u); err != nil && err != sql.ErrNoRows || h != 0 || u != 0 {
		t.Fatal("limits on a role that had none", h, u, err)
	}
	m, _, _ := s.Join("M", "", "")
	if s.inviteRule(m).any {
		t.Fatal("an older server's everyone may suddenly invite")
	}
}

// Nobody gives wider limits than their own.
func TestInviteLimitsGiven(t *testing.T) {
	s, err := openStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	owner, _, _ := s.Join("Owner", "", s.Settings().OwnerCode)
	m, _, _ := s.Join("M", "", "")
	r, err := s.SaveRole(owner, Role{Name: "Keepers", Perms: PermInvite | PermManageRoles, InviteHours: 48, InviteUses: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMemberRoles(owner, m.ID, []int64{r.ID}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		h, u int
		ok   bool
	}{{48, 5, true}, {24, 1, true}, {49, 5, false}, {48, 6, false}, {0, 1, false}, {24, 0, false}} {
		if _, err := s.SaveRole(m, Role{Name: "x", Perms: PermInvite, InviteHours: x.h, InviteUses: x.u}); (err == nil) != x.ok {
			t.Fatalf("%d hours, %d people: %v", x.h, x.u, err)
		}
	}
	if _, err := s.SaveRole(m, Role{Name: "x", Perms: PermInviteForever}); err == nil {
		t.Fatal("gave permanent invites without having them")
	}
}
