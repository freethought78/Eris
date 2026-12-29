package main

// Leaving a server, clearing out members long gone, and handing a server to
// another owner (DESIGN.md 16.31, 16.65).
//
// Who belongs here is in the community's record, signed by members (vault.go),
// so this server puts nobody out by itself: their app, or another member's,
// writes it there. What the record says about these the server reads as it
// comes in (vaultPut) and does its own part:
//
//   - "leaving": a member chose a day to leave; until then they can stay.
//   - "left": the day has come. Signed out everywhere, their profile, roles
//     and access gone, the name free again. Messages stay.
//   - "owner": the server is somebody else's from now on.
//
// Members nobody has seen for as long as the owner chose (off to begin with)
// are cleared out the same way, and the files they sent in chat go too. The
// server says who is due; the app of any administrator who is here writes it
// in the record and says "member-clear". For that it keeps one thing: the day
// a member was last here.

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// clearNotice: days between naming someone and clearing them out.
const clearNotice = 7

func dayOf(t time.Time) int64 { return t.Unix() / 86400 }

func (s *Store) initLeave() error {
	for _, col := range []string{
		`ALTER TABLE members ADD COLUMN last_day INTEGER NOT NULL DEFAULT 0`, // days since 1970
		`ALTER TABLE members ADD COLUMN leaving INTEGER NOT NULL DEFAULT 0`,  // Unix seconds, 0: they aren't
	} {
		if _, err := s.db.Exec(col); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	// (Counting starts now for those who were here before it was kept.)
	_, err := s.db.Exec(`UPDATE members SET last_day = ? WHERE last_day = 0`, dayOf(time.Now()))
	return err
}

// vaultEffects: what entries of the record mean for this server.
type vaultEffects struct {
	mode  string   // now public or private
	left  []Member // out of here
	owner int64    // whose it is now
}

// depart takes everything a member had here but what they said. files: also
// what they sent in chat. What's kept in rooms' Files, emoji and game packs
// are the server's, and stay.
func (s *Store) depart(id int64, files bool) error {
	var avatar, banner string
	if err := s.db.QueryRow(`SELECT avatar, banner FROM members WHERE id = ? AND removed = 0`, id).Scan(&avatar, &banner); err != nil {
		return errNotFound
	}
	if _, err := s.db.Exec(`UPDATE members SET removed = 1, token_hash = ?, pubkey = '', role = 'member', avatar = '', banner = '', profile = '', status = 'online',
		status_text = '', last_ip = '', leaving = 0 WHERE id = ?`, "left:"+randomToken(16), id); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM sessions WHERE member_id = ?`,
		`DELETE FROM member_roles WHERE member_id = ?`,
		`DELETE FROM room_access WHERE member_id = ? AND room_id NOT IN (SELECT id FROM rooms WHERE private = 'dm')`,
		`DELETE FROM wallets WHERE member_id = ?`,
		`DELETE FROM dm_closed WHERE member_id = ?`,
		`DELETE FROM invites WHERE by = ?`,
	} {
		if _, err := s.db.Exec(q, id); err != nil {
			return err
		}
	}
	for col, name := range map[string]string{"avatar": avatar, "banner": banner} { // (named by what's in them: two members can have the same)
		var n int
		if name != "" && s.db.QueryRow(`SELECT COUNT(*) FROM members WHERE `+col+` = ?`, name).Scan(&n) == nil && n == 0 {
			os.Remove(filepath.Join(s.dir, "avatars", name))
		}
	}
	if files {
		ids, err := s.fileIDs(`SELECT id FROM files WHERE member_id = ? AND shelf = 0`, id)
		if err != nil {
			return err
		}
		if _, err := s.db.Exec(`DELETE FROM files WHERE member_id = ? AND shelf = 0`, id); err != nil {
			return err
		}
		s.removeFiles(ids)
	}
	if err := s.roomsLeft(); err != nil {
		return err
	}
	// Private conversations nobody is left in.
	dms, err := s.fileIDs(`SELECT r.id FROM rooms r WHERE r.private = 'dm'
		AND EXISTS (SELECT 1 FROM room_access a WHERE a.room_id = r.id AND a.member_id = ?)
		AND NOT EXISTS (SELECT 1 FROM room_access a JOIN members m ON m.id = a.member_id WHERE a.room_id = r.id AND m.removed = 0)`, id)
	for _, d := range dms {
		room, _ := strconv.ParseInt(d, 10, 64)
		if err := s.DeleteRoom(room, 0); err != nil {
			log.Printf("leaving: a private conversation stays: %v", err)
		}
	}
	return err
}

// leaveChanged: a member leaves on that day (0: they stay).
func (s *Store) leaveChanged(id, on int64) {
	s.db.Exec(`UPDATE members SET leaving = ? WHERE id = ?`, on, id)
}

// leaversDue: whether someone's day to leave has come.
func (s *Store) leaversDue(now time.Time) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM members WHERE removed = 0 AND leaving > 0 AND leaving <= ?`, now.Unix()).Scan(&n)
	return n > 0
}

// Quiet is a member not seen for long.
type Quiet struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Last  int64  `json:"last"` // the day they were last here (days since 1970)
	Goes  int64  `json:"goes"` // the day they're cleared out
	Bytes int64  `json:"bytes"`
}

// quiet: who is cleared out within so many days. Never the owner or
// administrators, nor the member the server itself writes as.
func (s *Store) quiet(now time.Time, within int64) []Quiet {
	st := s.Settings()
	out := []Quiet{}
	if st.InactiveDays <= 0 {
		return out
	}
	ms, err := s.Members()
	if err != nil {
		return out
	}
	for _, m := range ms {
		if m.ID == st.ReportMember || s.isAdmin(m) {
			continue
		}
		q := Quiet{ID: m.ID, Name: m.Name}
		if s.db.QueryRow(`SELECT last_day, (SELECT COALESCE(SUM(size), 0) FROM files WHERE member_id = members.id AND shelf = 0) FROM members WHERE id = ?`, m.ID).Scan(&q.Last, &q.Bytes) != nil {
			continue
		}
		q.Last = max(q.Last, m.Joined/86400)
		q.Goes = max(q.Last+int64(st.InactiveDays), st.InactiveSince+clearNotice)
		if q.Goes <= dayOf(now)+within {
			out = append(out, q)
		}
	}
	return out
}

// Clear takes out a member who is due: an administrator's app says it, once
// it's in the record.
func (s *Store) Clear(by Member, id int64, now time.Time) (Member, error) {
	if !s.isAdmin(by) {
		return Member{}, errors.New("only administrators clear out members")
	}
	for _, q := range s.quiet(now, 0) {
		if q.ID == id {
			m, _ := s.ByID(id)
			return m, s.depart(id, true)
		}
	}
	return Member{}, errors.New("they aren't due to be cleared out")
}

// handOver: the server is another member's; who had it is an administrator.
func (s *Store) handOver(from, to int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE members SET role = 'admin' WHERE id = ?`, from); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE members SET role = 'owner', leaving = 0 WHERE id = ?`, to); err != nil {
		return err
	}
	// Private rooms from before rooms had makers were kept by who was the owner.
	if _, err := tx.Exec(`UPDATE rooms SET owner_id = ? WHERE owner_id = 0 AND private IN ('list', 'password')`, from); err != nil {
		return err
	}
	return tx.Commit()
}

// did: everyone hears what entries of the record changed here.
func (h *Hub) did(by Member, e vaultEffects) {
	for _, m := range e.left {
		log.Printf("%s left the server", m.Name)
		h.kick(m.ID, "you left this server")
		h.broadcast(encode(map[string]any{"type": "member-removed", "id": m.ID}))
	}
	if e.owner != 0 {
		m, _ := h.store.ByID(e.owner)
		log.Printf("%s made %s the owner of this server", by.Name, m.Name)
		h.rolesChanged([]int64{by.ID, e.owner})
	}
	if e.mode == "private" {
		h.rolesChanged(nil) // (everyone's role may no longer invite)
	}
}

// clearOut: an administrator's app reports who it took out of the record.
func (h *Hub) clearOut(c *client, ids []int64) {
	for _, id := range ids[:min(len(ids), 200)] {
		m, err := h.store.Clear(c.who(), id, time.Now())
		if err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		log.Printf("%s was cleared out: not here for %d days", m.Name, h.store.Settings().InactiveDays)
		h.kick(m.ID, "you weren't on this server for a long time, so it let your membership go; you can join again")
		h.broadcast(encode(map[string]any{"type": "member-removed", "id": m.ID}))
	}
}

// due tells the administrators here who is due to be cleared out: their apps
// do it, with nobody asked anything. to: just this one, who came online.
func (h *Hub) due(to *client) {
	ids := []int64{}
	for _, q := range h.store.quiet(time.Now(), 0) {
		ids = append(ids, q.ID)
	}
	if len(ids) == 0 {
		return
	}
	msg := encode(map[string]any{"type": "clear", "ids": ids})
	if to != nil {
		if h.store.isAdmin(to.who()) {
			to.send <- msg
		}
		return
	}
	h.mu.Lock()
	all := []*client{}
	for _, cs := range h.clients {
		for c := range cs {
			all = append(all, c)
		}
	}
	h.mu.Unlock()
	for _, c := range all {
		if h.store.isAdmin(c.who()) {
			select {
			case c.send <- msg:
			default:
			}
		}
	}
}

// watchLeavers: every hour, who's here now counts as seen today, and the apps
// hear when somebody's day has come.
func (h *Hub) watchLeavers() {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-h.done:
			return
		case now := <-t.C:
			h.mu.Lock()
			here := make([]int64, 0, len(h.clients))
			for id := range h.clients {
				here = append(here, id)
			}
			h.mu.Unlock()
			for _, id := range here {
				h.store.db.Exec(`UPDATE members SET last_day = ? WHERE id = ? AND last_day < ?`, dayOf(now), id, dayOf(now))
			}
			if h.store.leaversDue(now) {
				seq, _ := h.store.vaultTop("c")
				h.broadcast(encode(map[string]any{"type": "vault", "space": "c", "seq": seq}))
			}
			h.due(nil)
		}
	}
}
