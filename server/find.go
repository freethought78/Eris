package main

// Finding messages: pinned messages in a room, and searching every room a
// member can read (DESIGN.md 15).

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Store) initPins() error {
	if _, err := s.db.Exec(`ALTER TABLE messages ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

// Pin pins a message in its room, or takes the pin off. Those who can manage
// messages in the room, the room's owner, and either member of a direct
// message can.
func (s *Store) Pin(m Member, id int64, on bool) (Message, error) {
	msg, err := s.message(id)
	if err != nil {
		return Message{}, err
	}
	if !s.CanAccess(m, msg.RoomID) {
		return Message{}, errLocked
	}
	var private string
	_ = s.db.QueryRow(`SELECT private FROM rooms WHERE id = ?`, msg.RoomID).Scan(&private)
	if private != "dm" && !s.canIn(m, msg.RoomID, PermManageMessages) && !s.canChangeRoom(m, msg.RoomID) {
		return Message{}, errors.New("only the room's owner and those who manage messages pin them")
	}
	msg.Pinned = 0
	if on {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE room_id = ? AND pinned > 0`, msg.RoomID).Scan(&n)
		if n >= 50 {
			return Message{}, errors.New("a room has up to 50 pinned messages: take a pin off first")
		}
		msg.Pinned = time.Now().UnixMilli()
	}
	_, err = s.db.Exec(`UPDATE messages SET pinned = ? WHERE id = ?`, msg.Pinned, id)
	return msg, err
}

// Pins is a room's pinned messages, the newest pin first.
func (s *Store) Pins(roomID int64) ([]Message, error) {
	return s.messages(`WHERE m.room_id = ? AND m.pinned > 0 ORDER BY m.pinned DESC`, roomID)
}

// Search finds messages with all of q's words (any case) in the rooms m can
// read, or in one room, the newest first. Besides words: from:name (who
// wrote it; a name with spaces in quotes), before:2026-11-30, after:... and
// on:... (dates in this server's time zone).
func (s *Store) Search(m Member, q string, roomID int64, limit int) ([]Message, error) {
	var words, from []string
	var after, before int64
	for _, w := range searchTerms(strings.ToLower(q)) {
		k, v, _ := strings.Cut(w, ":")
		day, derr := time.ParseInLocation("2006-01-02", v, time.Local)
		switch {
		case k == "from" && v != "":
			from = append(from, v)
		case k == "after" && derr == nil:
			after = day.AddDate(0, 0, 1).UnixMilli()
		case k == "before" && derr == nil:
			before = day.UnixMilli()
		case k == "on" && derr == nil:
			after, before = day.UnixMilli(), day.AddDate(0, 0, 1).UnixMilli()
		default:
			words = append(words, w)
		}
	}
	if len(words) == 0 && len(from) == 0 && after == 0 && before == 0 {
		return []Message{}, nil
	}
	if len(words) > 8 {
		words = words[:8]
	}
	rooms, err := s.Rooms(m)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, r := range rooms {
		if r.Access && (roomID == 0 || r.ID == roomID) {
			ids = append(ids, strconv.FormatInt(r.ID, 10))
		}
	}
	if len(ids) == 0 {
		return []Message{}, nil
	}
	where := `WHERE m.room_id IN (` + strings.Join(ids, ",") + `)`
	args := []any{}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	for _, f := range from {
		where += ` AND lower(p.name) LIKE ? ESCAPE '\'`
		args = append(args, esc.Replace(f)+"%")
	}
	if after > 0 {
		where += ` AND m.at >= ?`
		args = append(args, after)
	}
	if before > 0 {
		where += ` AND m.at < ?`
		args = append(args, before)
	}
	for _, w := range words {
		where += ` AND (lower(m.text) LIKE ? ESCAPE '\' OR lower(p.name) LIKE ? ESCAPE '\' OR EXISTS (SELECT 1 FROM files f WHERE f.message_id = m.id AND lower(f.name) LIKE ? ESCAPE '\'))`
		like := "%" + esc.Replace(w) + "%"
		args = append(args, like, like, like)
	}
	args = append(args, limit)
	return s.messages(where+` ORDER BY m.id DESC LIMIT ?`, args...)
}

// searchTerms splits a search into words, keeping "quoted words" together
// (from:"Danny B").
func searchTerms(q string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range q {
		switch {
		case r == '"':
			quoted = !quoted
		case !quoted && (r == ' ' || r == '\t' || r == '\n'):
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func findRoutes(mux *http.ServeMux, store *Store) {
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.URL.Query().Get("room"), 10, 64)
		msgs, err := store.Search(m, r.URL.Query().Get("q"), room, 50)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, pollsSeenBy(msgs, m.ID))
	})
	mux.HandleFunc("GET /api/rooms/{id}/pins", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if !store.CanAccess(m, id) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errLocked.Error()})
			return
		}
		msgs, err := store.Pins(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, pollsSeenBy(msgs, m.ID))
	})
}
