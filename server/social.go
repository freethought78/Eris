package main

// Replies, reactions and direct messages (DESIGN.md 4.3, everyday chat).
//
// A reply points to an earlier message in the same room and carries a short
// quote of it. Reactions are emoji members put on a message, one of each per
// member. A direct message is a room of its own kind ("dm") for exactly two
// members: only they see it and go in, not even the owner and admins, and
// it isn't in the rooms list but under each one's direct messages. Its voice
// works like any room's, so it's a call too.

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Reply is the short quote a reply carries.
type Reply struct {
	ID     int64  `json:"id"`
	Member string `json:"member"`
	Text   string `json:"text"` // up to 120 characters
	Files  int    `json:"files"`
}

// lockedEmoji: a reaction as the apps lock it (the same emoji on the same
// message is always the same, so they can be counted: vault.go).
var lockedEmoji = regexp.MustCompile(`^e1\.[A-Za-z0-9_-]{30,150}$`)

// Reaction is one emoji on a message and who put it there.
type Reaction struct {
	Emoji   string  `json:"emoji"`
	Members []int64 `json:"members"`
}

func (s *Store) initSocial() error {
	// Older databases: the reply column comes later.
	if _, err := s.db.Exec(`ALTER TABLE messages ADD COLUMN reply_to INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	// Rooms' owners (who made them) and rooms that vanish when empty.
	for _, col := range []string{`ALTER TABLE rooms ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0`, `ALTER TABLE rooms ADD COLUMN temporary INTEGER NOT NULL DEFAULT 0`} {
		if _, err := s.db.Exec(col); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	// Direct messages a member closed (Dev Notes #84): hidden from them until
	// a newer message than upto comes.
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS dm_closed (
		member_id INTEGER NOT NULL, room_id INTEGER NOT NULL, upto INTEGER NOT NULL,
		PRIMARY KEY (member_id, room_id))`); err != nil {
		return err
	}
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS reactions (
		message_id INTEGER NOT NULL, member_id INTEGER NOT NULL, emoji TEXT NOT NULL, at INTEGER NOT NULL,
		PRIMARY KEY (message_id, member_id, emoji));
		CREATE INDEX IF NOT EXISTS reactions_message ON reactions(message_id)`)
	return err
}

// replyTo checks that a reply's message is in the same room.
func (s *Store) replyTo(roomID, id int64) (int64, error) {
	if id <= 0 {
		return 0, nil
	}
	var room int64
	if err := s.db.QueryRow(`SELECT room_id FROM messages WHERE id = ?`, id).Scan(&room); err != nil || room != roomID {
		return 0, errors.New("the message you're replying to is gone")
	}
	return id, nil
}

// fill adds replies' quotes and reactions to loaded messages.
func (s *Store) fill(msgs []Message) error {
	for i := range msgs {
		m := &msgs[i]
		m.Reactions = []Reaction{}
		if m.ReplyTo > 0 {
			var r Reply
			err := s.db.QueryRow(`SELECT m.id, COALESCE(p.name, '?'), m.text, (SELECT COUNT(*) FROM files f WHERE f.message_id = m.id)
				FROM messages m LEFT JOIN members p ON p.id = m.member_id WHERE m.id = ?`, m.ReplyTo).Scan(&r.ID, &r.Member, &r.Text, &r.Files)
			if err == nil {
				if utf8.RuneCountInString(r.Text) > 120 && !isLocked(r.Text) {
					r.Text = string([]rune(r.Text)[:120]) + "…"
				}
				m.Reply = &r
			}
		}
		rs, err := s.reactions(m.ID)
		if err != nil {
			return err
		}
		m.Reactions = rs
		if m.Poll, err = s.poll(m.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) reactions(messageID int64) ([]Reaction, error) {
	rows, err := s.db.Query(`SELECT emoji, member_id FROM reactions WHERE message_id = ? ORDER BY at, member_id`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reaction{}
	at := map[string]int{}
	for rows.Next() {
		var e string
		var id int64
		if rows.Scan(&e, &id) != nil {
			continue
		}
		i, ok := at[e]
		if !ok {
			i = len(out)
			at[e] = i
			out = append(out, Reaction{Emoji: e, Members: []int64{}})
		}
		out[i].Members = append(out[i].Members, id)
	}
	return out, rows.Err()
}

// React puts (on) or takes away a member's emoji on a message; it gives the
// message's room and reactions after.
func (s *Store) React(m Member, id int64, emoji string, on bool) (int64, []Reaction, error) {
	emoji = strings.TrimSpace(emoji)
	custom := strings.HasPrefix(emoji, ":") && strings.HasSuffix(emoji, ":") && emojiName.MatchString(strings.Trim(emoji, ":"))
	if emoji == "" || (!custom && !lockedEmoji.MatchString(emoji) && (len(emoji) > 32 || utf8.RuneCountInString(emoji) > 8)) {
		return 0, nil, errors.New("a reaction is one emoji")
	}
	var room int64
	if err := s.db.QueryRow(`SELECT room_id FROM messages WHERE id = ?`, id).Scan(&room); err != nil {
		return 0, nil, errNotFound
	}
	if !s.CanAccess(m, room) {
		return 0, nil, errLocked
	}
	if on && !s.canIn(m, room, PermReact) {
		return 0, nil, errors.New("you can't add reactions here")
	}
	var err error
	if on {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(DISTINCT emoji) FROM reactions WHERE message_id = ?`, id).Scan(&n)
		if n >= 20 {
			return 0, nil, errors.New("up to 20 different reactions on a message")
		}
		_, err = s.db.Exec(`INSERT OR IGNORE INTO reactions (message_id, member_id, emoji, at) VALUES (?, ?, ?, ?)`,
			id, m.ID, emoji, time.Now().UnixMilli())
	} else {
		_, err = s.db.Exec(`DELETE FROM reactions WHERE message_id = ? AND member_id = ? AND emoji = ?`, id, m.ID, emoji)
	}
	if err != nil {
		return 0, nil, err
	}
	rs, err := s.reactions(id)
	return room, rs, err
}

// OpenDM finds or makes the direct message room between m and another member.
func (s *Store) OpenDM(m Member, otherID int64) (int64, error) {
	if otherID == m.ID {
		return 0, errors.New("that's you")
	}
	if _, ok := s.ByID(otherID); !ok {
		return 0, errors.New("no such member")
	}
	var id int64
	err := s.db.QueryRow(`SELECT r.id FROM rooms r WHERE r.private = 'dm'
		AND EXISTS (SELECT 1 FROM room_access a WHERE a.room_id = r.id AND a.member_id = ?)
		AND EXISTS (SELECT 1 FROM room_access a WHERE a.room_id = r.id AND a.member_id = ?)`, m.ID, otherID).Scan(&id)
	if err == nil {
		s.db.Exec(`DELETE FROM dm_closed WHERE member_id = ? AND room_id = ?`, m.ID, id) // opened again
		return id, nil
	}
	if id, err = s.newRoomID(false); err != nil {
		return 0, err
	}
	if _, err := s.db.Exec(`INSERT INTO rooms (id, name, position, created, private) VALUES (?, 'direct message', 1000000, ?, 'dm')`, id, time.Now().Unix()); err != nil {
		return 0, err
	}
	if _, err := s.db.Exec(`INSERT INTO room_access (room_id, member_id) VALUES (?, ?), (?, ?)`, id, m.ID, id, otherID); err != nil {
		return 0, err
	}
	return id, nil
}

// CloseDM hides a direct message conversation from m's list until a new
// message comes (or they open it again).
func (s *Store) CloseDM(m Member, roomID int64) error {
	var priv string
	if err := s.db.QueryRow(`SELECT private FROM rooms WHERE id = ?`, roomID).Scan(&priv); err != nil || priv != "dm" || !s.CanAccess(m, roomID) {
		return errors.New("that isn't one of your direct messages")
	}
	var last int64
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM messages WHERE room_id = ?`, roomID).Scan(&last)
	_, err := s.db.Exec(`INSERT OR REPLACE INTO dm_closed (member_id, room_id, upto) VALUES (?, ?, ?)`, m.ID, roomID, last)
	return err
}

// dmClosedUpTo: the newest message when m closed a direct message (-1: not closed).
func (s *Store) dmClosedUpTo(memberID, roomID int64) int64 {
	upto := int64(-1)
	_ = s.db.QueryRow(`SELECT upto FROM dm_closed WHERE member_id = ? AND room_id = ?`, memberID, roomID).Scan(&upto)
	return upto
}

// reopenDM shows a direct message to everyone who'd closed it again (a new
// message came): their ids.
func (s *Store) reopenDM(roomID int64) []int64 {
	rows, err := s.db.Query(`SELECT member_id FROM dm_closed WHERE room_id = ?`, roomID)
	if err != nil {
		return nil
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) > 0 {
		s.db.Exec(`DELETE FROM dm_closed WHERE room_id = ?`, roomID)
	}
	return ids
}

// calls handles calling someone (a private room for the two, that vanishes
// when empty; they're rung), declining, and whispers (a private message
// that sounds for them).
func (h *Hub) calls(c *client, in inMsg) {
	me := c.who()
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	other, ok := h.store.ByID(in.To)
	if !ok || other.ID == me.ID {
		fail(errors.New("no such member"))
		return
	}
	switch in.Type {
	case "call":
		if !h.store.can(me, PermConnect) || !h.store.can(other, PermConnect) {
			fail(errors.New("a call needs both of you to be allowed to join calls here"))
			return
		}
		h.mu.Lock()
		online := len(h.clients[other.ID]) > 0
		h.mu.Unlock()
		if !online {
			fail(errors.New(other.Name + " isn't online"))
			return
		}
		if other.Status == "dnd" { // Do Not Disturb (Dev Notes #151): no calls until it ends
			fail(errors.New(other.Name + " doesn't want to be disturbed right now: send them a message instead"))
			return
		}
		name := trimRunes("Call: "+me.Name+" & "+other.Name, 32)
		id, err := h.store.CreateRoom(me, RoomSettings{Name: name, Private: "list", Allowed: []int64{other.ID}, Temporary: true})
		if err != nil {
			fail(err)
			return
		}
		h.sendRoomsTo(me.ID)
		h.sendRoomsTo(other.ID)
		c.send <- encode(map[string]any{"type": "call-started", "room_id": id, "to": other.ID})
		h.toMember(other.ID, encode(map[string]any{"type": "call-incoming", "room_id": id, "from": me.ID}))
	case "call-decline":
		h.toMember(other.ID, encode(map[string]any{"type": "call-declined", "room_id": in.RoomID, "from": me.ID}))
	case "whisper":
		id, err := h.store.OpenDM(me, other.ID)
		if err != nil {
			fail(err)
			return
		}
		if h.store.locked() && !isLocked(in.Text) {
			fail(errNotLocked)
			return
		}
		m, err := h.store.AddMessage(me, id, in.Text, nil, 0)
		if err != nil {
			fail(err)
			return
		}
		h.sendRoomsTo(me.ID)
		h.sendRoomsTo(other.ID)
		h.toRoom(id, encode(map[string]any{"type": "message", "message": m}))
	}
}
