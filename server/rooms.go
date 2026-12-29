package main

// Rooms and who can go in them. A room holds a text chat now and its voice
// later, TeamSpeak-style (DESIGN.md 4.3): no direct calls, everything happens
// in rooms. The owner and admins create, change and remove rooms; a room can
// be private, by password or by a members list (see Room.Private).

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// RoomSettings is what the owner sets for a room.
type RoomSettings struct {
	Name      string  `json:"name"`
	Private   string  `json:"private"`   // "", "password" or "list"
	Password  string  `json:"password"`  // a new password; empty keeps the old one
	Allowed   []int64 `json:"allowed"`   // for "list"
	Temporary bool    `json:"temporary"` // the room vanishes when everyone has left
	MicQueue  bool    `json:"mic_queue"` // its call takes turns (queue.go)
	PcSound   bool    `json:"pc_sound"`  // members may send their PC's sound into its call (#220)
	Topic     *string `json:"topic"`     // a line under its name; nil keeps it
	// Door: a password room's, made by the app from the password, which it
	// keeps to itself (vault.go): {salt, pub, box}. nil keeps it.
	Door *json.RawMessage `json:"door"`
	// Perms replaces its per-room permissions (perms.go); nil keeps them.
	Perms *[]RoomPerm `json:"perms"`

	made bool // being made: it was never open to everybody
}

var errPrivate = errors.New(`a room is open to everyone (""), by "password" or by "list"`)

func passHash(salt, password string) string {
	h := sha256.Sum256([]byte(salt + "\x00" + password))
	return salt + ":" + hex.EncodeToString(h[:])
}

func passMatches(stored, password string) bool {
	salt, _, ok := cutString(stored, ":")
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(passHash(salt, password)), []byte(stored)) == 1
}

func cutString(s, sep string) (string, string, bool) {
	for i := 0; i+len(sep) <= len(s); i++ {
		if s[i:i+len(sep)] == sep {
			return s[:i], s[i+len(sep):], true
		}
	}
	return s, "", false
}

// CanAccess says whether m can read and talk in a room.
func (s *Store) CanAccess(m Member, roomID int64) bool {
	var private string
	var made int64
	if err := s.db.QueryRow(`SELECT private, owner_id FROM rooms WHERE id = ?`, roomID).Scan(&private, &made); err != nil {
		return false
	}
	if private != "dm" && !s.canIn(m, roomID, PermView) {
		return false // the room hides itself from them (perms.go)
	}
	if private == "" {
		return true
	}
	// Whoever made it (a room from before rooms had owners: the server's
	// owner). Administrators see that a private room is there, and can delete
	// it, but don't go in (DESIGN.md 16.63).
	if private != "dm" && (made != 0 && made == m.ID || made == 0 && m.Role == "owner") {
		return true
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM room_access WHERE room_id = ? AND member_id = ?`, roomID, m.ID).Scan(&n)
	return n > 0
}

// Rooms lists the rooms in order, as member m sees them.
func (s *Store) Rooms(m Member) ([]Room, error) {
	rows, err := s.db.Query(`SELECT r.id, r.name, r.position, r.private, COALESCE(MAX(x.id), 0), r.owner_id, r.temporary, r.has_table, r.mic_queue, r.pc_sound, r.topic, r.has_files, r.door
		FROM rooms r LEFT JOIN messages x ON x.room_id = r.id
		GROUP BY r.id ORDER BY r.position, r.id`)
	if err != nil {
		return nil, err
	}
	all := []Room{}
	for rows.Next() {
		var r Room
		var door string
		if err := rows.Scan(&r.ID, &r.Name, &r.Position, &r.Private, &r.LastID, &r.Owner, &r.Temporary, &r.Table, &r.MicQueue, &r.PcSound, &r.Topic, &r.Files, &door); err != nil {
			rows.Close()
			return nil, err
		}
		if r.Private == "password" && door != "" {
			r.Door = json.RawMessage(door)
		}
		all = append(all, r)
	}
	rows.Close()
	out := all[:0]
	table, files := s.hasModule("table"), s.hasModule("files")
	for _, r := range all {
		r.Table, r.Files = r.Table && table, r.Files && files
		if r.Private == "list" && !s.CanAccess(m, r.ID) {
			if !s.isAdmin(m) {
				continue // a members-list room isn't shown to those not on it
			}
			r.Topic = "" // (administrators: only that it's there)
		}
		if r.Private != "dm" && !s.canIn(m, r.ID, PermView) {
			continue // nor one that hides itself from them
		}
		if r.Private != "dm" {
			out = append(out, r)
			continue
		}
		// Only the two members' direct messages, named for the other one,
		// and not one they closed (until a newer message).
		if upto := s.dmClosedUpTo(m.ID, r.ID); upto >= 0 && r.LastID <= upto {
			continue
		}
		ids, _ := s.allowed(r.ID)
		for _, id := range ids {
			if id == m.ID {
				for _, o := range ids {
					if o != m.ID {
						r.With = o
					}
				}
				out = append(out, r)
				break
			}
		}
	}
	for i := range out {
		r := &out[i]
		r.Access = s.CanAccess(m, r.ID)
		r.MyPerms = s.roomPerms(m, r.ID)
		if r.Private != "dm" && s.canChangeRoom(m, r.ID) {
			r.Perms = s.RoomPerms(r.ID)
		}
		if !r.Access {
			r.LastID = 0
		}
		if r.Private == "list" && r.Access {
			r.Allowed, _ = s.allowed(r.ID) // who may come in, for everyone who may
			// Its owner is one of its members too (Dev Notes #77): who made it,
			// or for a room from before rooms had owners, the server's owner.
			own := r.Owner
			if own == 0 {
				_ = s.db.QueryRow(`SELECT id FROM members WHERE role = 'owner' ORDER BY id LIMIT 1`).Scan(&own)
			}
			if own != 0 && !slices.Contains(r.Allowed, own) {
				r.Allowed = append([]int64{own}, r.Allowed...)
			}
		}
	}
	return out, nil
}

func (s *Store) allowed(roomID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT member_id FROM room_access WHERE room_id = ? ORDER BY member_id`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// CreateRoom adds a room at the end of the list, owned by whoever made it.
// Rooms members make vanish when everyone has left (the owner and admins
// choose); a members-list room includes its maker.
func (s *Store) CreateRoom(by Member, rs RoomSettings) (int64, error) {
	name, err := roomName(rs.Name)
	if err != nil {
		return 0, err
	}
	temp := rs.Temporary || !s.can(by, PermManageRooms)
	rs.Temporary = temp
	if rs.Private == "list" && by.ID != 0 {
		rs.Allowed = append(rs.Allowed, by.ID)
	}
	id, err := s.newRoomID(false)
	if err != nil {
		return 0, err
	}
	if _, err := s.db.Exec(`INSERT INTO rooms (id, name, position, created, owner_id, temporary)
		VALUES (?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM rooms), ?, ?, ?)`, id, name, time.Now().Unix(), by.ID, temp); err != nil {
		return 0, err
	}
	if rs.Private != "" || rs.MicQueue || rs.PcSound || (rs.Topic != nil && *rs.Topic != "") {
		rs.made = true
		if err := s.UpdateRoom(id, rs); err != nil {
			s.db.Exec(`DELETE FROM rooms WHERE id = ?`, id)
			return 0, err
		}
	}
	return id, nil
}

// UpdateRoom changes a room's name and privacy, all of it or nothing. Making it private, changing
// its kind or giving a new password lets nobody in until they give the (new)
// password or are on the list.
func (s *Store) UpdateRoom(id int64, rs RoomSettings) error {
	name, err := roomName(rs.Name)
	if err != nil {
		return err
	}
	var oldPrivate, oldHash, oldDoor string
	if err := s.db.QueryRow(`SELECT private, pass_hash FROM rooms WHERE id = ?`, id).Scan(&oldPrivate, &oldHash); err != nil {
		return errNotFound
	}
	if oldPrivate == "dm" {
		return errors.New("a direct message isn't a room to change")
	}
	hash, door := "", ""
	switch rs.Private {
	case "":
	case "password":
		hash = oldHash
		if rs.Password != "" {
			hash = passHash(randomToken(12), rs.Password)
		}
		_ = s.db.QueryRow(`SELECT door FROM rooms WHERE id = ?`, id).Scan(&oldDoor)
		door = oldDoor
		if rs.Door != nil && len(*rs.Door) < 1000 && json.Valid(*rs.Door) {
			door, hash = string(*rs.Door), ""
		}
		if hash == "" && door == "" {
			return errors.New("a password room needs a password")
		}
	case "list":
	default:
		return errPrivate
	}
	if oldPrivate == "" && rs.Private != "" && !rs.made && s.openRooms() <= 1 {
		return errLastOpen
	}
	topic := ""
	if rs.Topic != nil {
		topic = strings.TrimSpace(strings.ReplaceAll(*rs.Topic, "\n", " "))
		if utf8.RuneCountInString(topic) > 300 {
			return errors.New("a room's topic is up to 300 characters")
		}
	}
	if rs.Temporary {
		var files int
		_ = s.db.QueryRow(`SELECT has_files FROM rooms WHERE id = ?`, id).Scan(&files)
		if files == 1 {
			return errors.New("this room keeps files for good, so it can't disappear when everyone has left: take its Files tab away first")
		}
	}
	reset := rs.Private != oldPrivate || hash != oldHash || door != oldDoor && rs.Private == "password" || rs.Private == "list"
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE rooms SET name = ?, private = ?, pass_hash = ?, temporary = ?, mic_queue = ?, pc_sound = ?, door = ? WHERE id = ?`, name, rs.Private, hash, rs.Temporary, rs.MicQueue, rs.PcSound, door, id); err != nil {
		return err
	}
	if rs.Topic != nil {
		if _, err := tx.Exec(`UPDATE rooms SET topic = ? WHERE id = ?`, topic, id); err != nil {
			return err
		}
	}
	if reset {
		if _, err := tx.Exec(`DELETE FROM room_access WHERE room_id = ?`, id); err != nil {
			return err
		}
	}
	if rs.Private == "list" {
		for _, mid := range rs.Allowed {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO room_access (room_id, member_id)
				SELECT ?, id FROM members WHERE id = ?`, id, mid); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// Unlock lets m into a password room for good (until its password changes).
func (s *Store) Unlock(m Member, id int64, password string) error {
	var private, hash string
	if err := s.db.QueryRow(`SELECT private, pass_hash FROM rooms WHERE id = ?`, id).Scan(&private, &hash); err != nil {
		return errNotFound
	}
	if private != "password" {
		return errors.New("that room has no password")
	}
	if !passMatches(hash, password) {
		return errors.New("wrong room password")
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO room_access (room_id, member_id) VALUES (?, ?)`, id, m.ID)
	return err
}

// RoomOwner is who made a room (0: nobody, e.g. the first Lobby).
func (s *Store) RoomOwner(id int64) int64 {
	var o int64
	_ = s.db.QueryRow(`SELECT owner_id FROM rooms WHERE id = ?`, id).Scan(&o)
	return o
}

// canChangeRoom: those who manage rooms change any they can go in, and
// administrators delete private ones too; members, their own.
func (s *Store) canChangeRoom(m Member, id int64) bool {
	return (m.ID != 0 && s.RoomOwner(id) == m.ID) || s.can(m, PermManageRooms) && (s.isAdmin(m) || s.CanAccess(m, id))
}

// keepsRoom: who says whether a room is private, for whom, and its password:
// only whoever made it (the owner, 2026-12-29), as the room's own record takes
// it from nobody else (vault.mjs). One nobody in particular made: the server's
// owner.
func (s *Store) keepsRoom(m Member, id int64) bool {
	made := s.RoomOwner(id)
	return made != 0 && made == m.ID || made == 0 && m.Role == "owner"
}

// asItIs: settings for a room with who may go in left as it is now.
func (s *Store) asItIs(id int64, rs RoomSettings) RoomSettings {
	rs.Password, rs.Door = "", nil
	_ = s.db.QueryRow(`SELECT private FROM rooms WHERE id = ?`, id).Scan(&rs.Private)
	rs.Allowed, _ = s.allowed(id)
	return rs
}

// ClaimRoom: a private room whose maker is gone is run by whoever has been in
// it longest: its record says who, and their app tells the server.
func (s *Store) ClaimRoom(m Member, id int64) error {
	_, there := s.ByID(s.RoomOwner(id))
	seq, _ := s.vaultTop("r" + strconv.FormatInt(id, 10))
	if made := s.RoomOwner(id); made == 0 || there || seq == 0 || !s.CanAccess(m, id) {
		return errors.New("that room isn't yours to run")
	}
	_, err := s.db.Exec(`UPDATE rooms SET owner_id = ? WHERE id = ?`, m.ID, id)
	return err
}

// temporaryRooms lists the rooms that vanish when empty.
func (s *Store) temporaryRooms() []int64 {
	rows, err := s.db.Query(`SELECT id FROM rooms WHERE temporary = 1`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// sweepRooms removes rooms that vanish when empty, once nobody has been in
// their voice for a while (a new room gets the same time
// before it goes, to be joined).
func (h *Hub) sweepRooms(grace time.Duration) {
	empty := map[int64]time.Time{}
	t := time.NewTicker(grace / 6)
	defer t.Stop()
	for {
		select {
		case <-h.done:
			return
		case <-t.C:
		}
		now := time.Now()
		gone := false
		for _, id := range h.store.temporaryRooms() {
			if h.roomInUse(id) {
				delete(empty, id)
				continue
			}
			since, ok := empty[id]
			if !ok {
				empty[id] = now
				continue
			}
			if now.Sub(since) >= grace {
				delete(empty, id)
				if err := h.store.DeleteRoom(id, 0); err == nil {
					h.dropTable(id)
					log.Printf("room %d: everyone had left, so it went (it vanishes when empty)", id)
					gone = true
				}
			}
		}
		if gone {
			h.sendRooms()
		}
	}
}

// roomInUse: someone is in its voice. Only that: someone who merely still
// has its table on screen kept a vanishing room alive after everyone had
// left its call (Dev Notes #85); its table goes with it.
func (h *Hub) roomInUse(id int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, rid := range h.voice {
		if rid == id {
			return true
		}
	}
	return false
}
