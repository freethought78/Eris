package main

// Profiles and moderation: avatars, a status (online, away, busy,
// invisible), and the owner's and admins' tools: the owner makes members
// admins (and back); the owner and admins remove members (they can join
// again with the link, as new members) or ban them (their internet address
// can't join again until unbanned). The owner can't be removed; admins
// can't remove other admins.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var statuses = map[string]bool{"online": true, "away": true, "busy": true, "dnd": true, "invisible": true}

func (s *Store) initMembers() error {
	for _, col := range []string{
		`ALTER TABLE members ADD COLUMN status TEXT NOT NULL DEFAULT 'online'`,
		`ALTER TABLE members ADD COLUMN avatar TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN removed INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE members ADD COLUMN last_ip TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN status_text TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := s.db.Exec(col); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	if err := s.initRoles(); err != nil {
		return err
	}
	if err := s.initKeys(); err != nil {
		return err
	}
	if err := s.initProfiles(); err != nil {
		return err
	}
	if err := s.initRoomPerms(); err != nil {
		return err
	}
	if err := s.initUsage(); err != nil {
		return err
	}
	if err := s.initInvites(); err != nil {
		return err
	}
	if err := s.initPolls(); err != nil {
		return err
	}
	if err := s.initPins(); err != nil {
		return err
	}
	if err := s.initMicQueue(); err != nil {
		return err
	}
	if err := s.initWallets(); err != nil {
		return err
	}
	if err := s.initPacks(); err != nil {
		return err
	}
	if err := s.initTables(); err != nil {
		return err
	}
	if err := s.initEmoji(); err != nil {
		return err
	}
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS bans (
		ip TEXT PRIMARY KEY, member_id INTEGER NOT NULL, name TEXT NOT NULL, at INTEGER NOT NULL)`)
	if err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(s.dir, "avatars"), 0o700)
}

// SetNote sets a member's status message (up to 120 letters; empty clears it).
func (s *Store) SetNote(id int64, text string) error {
	_, err := s.db.Exec(`UPDATE members SET status_text = ? WHERE id = ?`, trimRunes(strings.Join(strings.Fields(text), " "), 120), id)
	return err
}

// SetStatus changes a member's status.
func (s *Store) SetStatus(id int64, status string) error {
	if !statuses[status] {
		return errors.New("a status is online, away, busy, dnd or invisible")
	}
	_, err := s.db.Exec(`UPDATE members SET status = ? WHERE id = ?`, status, id)
	return err
}

// awayOffOnce: apps up to 0.21.0 stored Away when their member was idle, and
// could leave it there for good (DESIGN.md 16.48). Being idle isn't stored
// any more, and those can't be told from an Away someone chose, so everyone
// who was Away is Online again, once.
func (s *Store) awayOffOnce() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS done_once (name TEXT PRIMARY KEY, at INTEGER NOT NULL)`); err != nil {
		return err
	}
	const name = "away-off-2026-12-19"
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM done_once WHERE name = ?`, name).Scan(&n); err != nil || n > 0 {
		return err
	}
	if _, err := s.db.Exec(`UPDATE members SET status = 'online' WHERE status = 'away'`); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO done_once (name, at) VALUES (?, ?)`, name, time.Now().Unix())
	return err
}

// SetAvatar stores a member's picture, cut to the chosen square and made
// small (avatarimg.go); nil removes it. It returns the picture's new name (a
// hash, so apps fetch it again when it changes).
func (s *Store) SetAvatar(id int64, body []byte, crop Crop) (string, error) {
	var old string
	_ = s.db.QueryRow(`SELECT avatar FROM members WHERE id = ?`, id).Scan(&old)
	name := ""
	if body != nil {
		var ext string
		var err error
		if body, ext, err = makeAvatar(body, crop); err != nil {
			return "", err
		}
		sum := sha256.Sum256(body)
		name = hex.EncodeToString(sum[:8]) + "." + ext
		if err := os.WriteFile(filepath.Join(s.dir, "avatars", name), body, 0o600); err != nil {
			return "", err
		}
	}
	if _, err := s.db.Exec(`UPDATE members SET avatar = ? WHERE id = ?`, name, id); err != nil {
		return "", err
	}
	if old != "" && old != name {
		os.Remove(filepath.Join(s.dir, "avatars", old))
	}
	return name, nil
}

// SetRole makes a member an admin or a member again (the owner's choice).
func (s *Store) SetRole(by Member, id int64, role string) (Member, error) {
	if by.Role != "owner" {
		return Member{}, errors.New("only the owner makes admins")
	}
	if role != "admin" && role != "member" {
		return Member{}, errors.New("a role is admin or member")
	}
	m, ok := s.ByID(id)
	if !ok {
		return Member{}, errNotFound
	}
	if m.Role == "owner" {
		return Member{}, errors.New("the owner stays the owner")
	}
	if _, err := s.db.Exec(`UPDATE members SET role = ? WHERE id = ?`, role, id); err != nil {
		return Member{}, err
	}
	m.Role = role
	return m, nil
}

// canManage: the owner manages anyone but themself; administrators manage
// those who aren't administrators.
func (s *Store) canManage(by, m Member) bool {
	return m.ID != by.ID && m.Role != "owner" && (by.Role == "owner" || (s.isAdmin(by) && !s.isAdmin(m)))
}

// Remove takes a member off the server (their token stops working); with
// ban, their last internet address can't join again.
func (s *Store) Remove(by Member, id int64, ban bool) (Member, error) {
	m, ok := s.ByID(id)
	if !ok {
		return Member{}, errNotFound
	}
	switch {
	case ban && !s.can(by, PermBan):
		return Member{}, errors.New("you can't ban members here")
	case !ban && !s.can(by, PermRemove):
		return Member{}, errors.New("you can't remove members here")
	case m.Role == "owner":
		return Member{}, errors.New("the owner can't be removed")
	case s.isAdmin(m) && by.Role != "owner":
		return Member{}, errors.New("only the owner removes administrators")
	case m.ID == by.ID:
		return Member{}, errors.New("that's you")
	}
	if _, err := s.db.Exec(`UPDATE members SET removed = 1, token_hash = ?, pubkey = '' WHERE id = ?`, "removed:"+randomToken(16), id); err != nil {
		return Member{}, err
	}
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE member_id = ?`, id) // every device signed out
	if ban {
		var ip string
		_ = s.db.QueryRow(`SELECT last_ip FROM members WHERE id = ?`, id).Scan(&ip)
		if a := net.ParseIP(ip); ip != "" && (a == nil || !a.IsLoopback()) { // never this PC itself
			if _, err := s.db.Exec(`INSERT OR REPLACE INTO bans (ip, member_id, name, at) VALUES (?, ?, ?, ?)`,
				ip, id, m.Name, time.Now().Unix()); err != nil {
				return Member{}, err
			}
		}
	}
	return m, nil
}

// Ban is one banned address (for the owner's list).
type Ban struct {
	IP       string `json:"ip"`
	MemberID int64  `json:"member_id"`
	Name     string `json:"name"`
	At       int64  `json:"at"`
}

func (s *Store) Bans() ([]Ban, error) {
	rows, err := s.db.Query(`SELECT ip, member_id, name, at FROM bans ORDER BY at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ban{}
	for rows.Next() {
		var b Ban
		if rows.Scan(&b.IP, &b.MemberID, &b.Name, &b.At) == nil {
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

func (s *Store) Unban(ip string) error {
	_, err := s.db.Exec(`DELETE FROM bans WHERE ip = ?`, ip)
	return err
}

func (s *Store) banned(ip string) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM bans WHERE ip = ?`, ip).Scan(&n)
	return n > 0
}

func (s *Store) seen(id int64, ip string) {
	s.db.Exec(`UPDATE members SET last_ip = ? WHERE id = ?`, ip, id)
}

func hostOf(remote string) string {
	h, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return h
}

var errBanned = errors.New("you're banned from this server")

// memberRoutes adds the avatar endpoints.
func memberRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	// POST /api/avatar?x=&y=&side= (the square to keep), and &member= for
	// the owner or an admin changing someone else's picture.
	mux.HandleFunc("POST /api/avatar", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		q := r.URL.Query()
		target := m.ID
		if v := q.Get("member"); v != "" {
			id, _ := strconv.ParseInt(v, 10, 64)
			t, ok := store.ByID(id)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such member"})
				return
			}
			if id != m.ID && !store.canManage(m, t) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "only the owner and admins change others' pictures (admins: members only)"})
				return
			}
			target = id
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarIn))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "that picture is over 100 MB"})
			return
		}
		num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
		var name string
		if len(body) == 0 {
			name, err = store.SetAvatar(target, nil, Crop{})
		} else {
			name, err = store.SetAvatar(target, body, Crop{X: num("x"), Y: num("y"), Side: num("side")})
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		hub.memberChanged(target)
		writeJSON(w, http.StatusOK, map[string]any{"avatar": name})
	})
	mux.HandleFunc("GET /api/avatar/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		m, ok := store.ByID(id)
		if !ok || m.Avatar == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(store.dir, "avatars", m.Avatar))
	})
}
