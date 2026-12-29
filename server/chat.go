package main

// Rooms: their text chat, messages and files (DESIGN.md 3.3 and 4.3).
//
// Messages travel over the live connection (hub.go): the app sends
// {"type":"message","room_id":ID,"text":"...","files":["id",...]} and
// every app gets {"type":"message","message":{...}}. History comes from
// GET /api/rooms/{id}/messages?before=ID. Files are uploaded first
// (POST /api/files?name=...), then sent with a message; GET /api/files/{id}
// serves them to anyone who has the id (a long random one, only ever given
// to members, in messages), so images can show inline in the app.
//
// An hourly cleanup removes messages and files past their retention, files
// never sent with a message, and the oldest files when storage is over its
// limit.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxMessage = 4000 // characters

// Room is a room: its text chat now, its voice later (DESIGN.md 4.3).
type Room struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Position int64  `json:"position"`
	LastID   int64  `json:"last_id"` // newest message, for unread markers (0 without access)
	// Private is "" (everyone), "password" (anyone who gives the password;
	// the server remembers who did) or "list" (only the members the owner
	// picked). The owner and admins can always go in.
	Private   string          `json:"private"`
	Access    bool            `json:"access"`              // whether the member this view is for can go in
	Allowed   []int64         `json:"allowed,omitempty"`   // a list room's members, for the owner and admins
	With      int64           `json:"with,omitempty"`      // a direct message room: the other member
	Owner     int64           `json:"owner,omitempty"`     // who made it (they can change it)
	Temporary bool            `json:"temporary,omitempty"` // it vanishes when everyone has left
	Table     bool            `json:"table,omitempty"`     // its owner put a table in it
	Files     bool            `json:"files,omitempty"`     // it keeps files, in folders (shelf.go)
	MicQueue  bool            `json:"mic_queue,omitempty"` // its call takes turns (queue.go)
	PcSound   bool            `json:"pc_sound,omitempty"`  // members may send their PC's sound into its call (#220)
	Topic     string          `json:"topic,omitempty"`     // a line under its name
	MyPerms   Perm            `json:"my_perms"`            // what the member this view is for may do in it (perms.go)
	Perms     []RoomPerm      `json:"perms,omitempty"`     // its own permissions, for those who can change it
	Door      json.RawMessage `json:"door,omitempty"`      // a password room's (vault.go): what its password is tried on
}

// FileInfo is an uploaded file.
type FileInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	// Key: the file is in outside storage, encrypted with this key (efile.go).
	Key    string `json:"key,omitempty"`
	shelf  int64  // kept in a room's files (shelf.go), as this entry
	stored string // "" on this disk, "r2" outside, "wait" while its upload is on the way
}

// Message is one chat message.
type Message struct {
	ID        int64      `json:"id"`
	RoomID    int64      `json:"room_id"`
	MemberID  int64      `json:"member_id"`
	Member    string     `json:"member"`
	Text      string     `json:"text"`
	At        int64      `json:"at"`     // unix ms
	Edited    int64      `json:"edited"` // unix ms, 0 if never
	Files     []FileInfo `json:"files"`
	ReplyTo   int64      `json:"reply_to,omitempty"` // the message this answers
	Reply     *Reply     `json:"reply,omitempty"`    // ...quoted
	Reactions []Reaction `json:"reactions"`
	Pinned    int64      `json:"pinned,omitempty"` // unix ms when pinned (find.go)
	Poll      *Poll      `json:"poll,omitempty"`   // polls.go
	Everyone  bool       `json:"everyone"`         // an @everyone in it counts: they may, in this room
}

var (
	errNotFound = errors.New("not found")
	errNotYours = errors.New("that isn't yours")
	errBadName  = errors.New("a room name is 1 to 32 characters")
	errLocked   = errors.New("that room is private")
	errLastOpen = errors.New("a server keeps at least one room that's open to everybody")
)

func (s *Store) initChat() error {
	if _, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS rooms (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL, position INTEGER NOT NULL, created INTEGER NOT NULL,
			private TEXT NOT NULL DEFAULT '', pass_hash TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS room_access (
			room_id INTEGER NOT NULL, member_id INTEGER NOT NULL, PRIMARY KEY (room_id, member_id));
		CREATE TABLE IF NOT EXISTS messages (
			id INTEGER PRIMARY KEY, room_id INTEGER NOT NULL, member_id INTEGER NOT NULL,
			text TEXT NOT NULL, at INTEGER NOT NULL, edited INTEGER NOT NULL DEFAULT 0);
		CREATE INDEX IF NOT EXISTS messages_room ON messages(room_id, id);
		CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY, message_id INTEGER, member_id INTEGER NOT NULL,
			name TEXT NOT NULL, type TEXT NOT NULL, size INTEGER NOT NULL, at INTEGER NOT NULL);
		CREATE INDEX IF NOT EXISTS files_message ON files(message_id);
	`); err != nil {
		return err
	}
	// Files in outside storage (r2.go): where each is, its key, and deletes
	// that failed, tried again each hour.
	for _, q := range []string{
		`ALTER TABLE files ADD COLUMN stored TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE files ADD COLUMN fkey TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := s.db.Exec(q); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS r2_trash (object TEXT PRIMARY KEY, at INTEGER NOT NULL)`); err != nil {
		return err
	}
	if err := s.initSocial(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.dir, "files"), 0o700); err != nil {
		return err
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		id, err := s.newRoomID(true)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(`INSERT INTO rooms (id, name, position, created) VALUES (?, 'Lobby', 0, ?)`, id, time.Now().Unix())
		return err
	}
	return nil
}

func roomName(name string) (string, error) {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "#"))
	if l := utf8.RuneCountInString(name); l < 1 || l > 32 {
		return "", errBadName
	}
	return name, nil
}

// newRoomID: a number no room ever had here. The apps keep a private room's
// record by its number (vault.mjs), and permissions and more hang on it: used
// again, the new room is taken for the old one, and its record for a forged
// one (2026-12-29). A server from before this doesn't know which numbers it
// has used, so it goes on well above them.
func (s *Store) newRoomID(first bool) (int64, error) {
	var top, id int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM rooms`).Scan(&top); err != nil {
		return 0, err
	}
	err := s.UpdateSettings(func(st *Settings) error {
		if st.LastRoom == 0 && !first {
			top += 1000
		}
		st.LastRoom = max(st.LastRoom, top) + 1
		id = st.LastRoom
		return nil
	})
	return id, err
}

// tidyRooms, at the start: what still names rooms that are gone goes, and open
// rooms whose maker is gone are nobody's in particular.
func (s *Store) tidyRooms() error {
	if _, err := s.db.Exec(`DELETE FROM room_perms WHERE room_id NOT IN (SELECT id FROM rooms);
		DELETE FROM dm_closed WHERE room_id NOT IN (SELECT id FROM rooms);
		DELETE FROM tables WHERE room_id NOT IN (SELECT id FROM rooms)`); err != nil {
		return err
	}
	return s.roomsLeft()
}

// roomsLeft: makers who are gone leave their open rooms to those who manage
// rooms. A private one (or one that was) goes to whoever runs it by its own
// record, whose app says so (ClaimRoom).
func (s *Store) roomsLeft() error {
	_, err := s.db.Exec(`UPDATE rooms SET owner_id = 0 WHERE owner_id != 0 AND private = ''
		AND owner_id NOT IN (SELECT id FROM members WHERE removed = 0) AND 'r' || id NOT IN (SELECT space FROM vault_log)`)
	return err
}

// openRooms: how many rooms everybody may go in.
func (s *Store) openRooms() (n int) {
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM rooms WHERE private = ''`).Scan(&n)
	return n
}

// DeleteRoom removes a room with its messages and files; the last
// room can't go, nor the last one open to everybody.
// kept: how many files kept in it whoever deletes it was shown and said yes
// to: they go too. Another number than there are: nothing is deleted.
func (s *Store) DeleteRoom(id int64, kept int) error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM rooms WHERE private != 'dm'`).Scan(&n); err != nil {
		return err
	}
	var private string
	_ = s.db.QueryRow(`SELECT private FROM rooms WHERE id = ?`, id).Scan(&private)
	if n <= 1 && private != "dm" {
		return errors.New("a server keeps at least one room")
	}
	if private == "" && s.openRooms() <= 1 {
		return errLastOpen
	}
	if n := s.shelfCount(id); n != kept {
		return fmt.Errorf("this room keeps files (%d), which go with it: delete it again to see which", n)
	}
	files, err := s.fileIDs(`SELECT f.id FROM files f JOIN messages m ON m.id = f.message_id WHERE m.room_id = ?`, id)
	if err != nil {
		return err
	}
	if err := s.shelfDrop(`SELECT id FROM shelf WHERE room_id = ?`, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM files WHERE message_id IN (SELECT id FROM messages WHERE room_id = ?);
		DELETE FROM reactions WHERE message_id IN (SELECT id FROM messages WHERE room_id = ?);
		DELETE FROM polls WHERE message_id IN (SELECT id FROM messages WHERE room_id = ?);
		DELETE FROM poll_votes WHERE message_id IN (SELECT id FROM messages WHERE room_id = ?);
		DELETE FROM messages WHERE room_id = ?; DELETE FROM room_access WHERE room_id = ?;
		DELETE FROM room_perms WHERE room_id = ?; DELETE FROM dm_closed WHERE room_id = ?; DELETE FROM tables WHERE room_id = ?;
		DELETE FROM rooms WHERE id = ?`, id, id, id, id, id, id, id, id, id, id); err != nil {
		return err
	}
	s.removeFiles(files)
	s.vaultDrop(id)
	return nil
}

func (s *Store) roomExists(id int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM rooms WHERE id = ?`, id).Scan(&n)
	return n > 0
}

// AddMessage stores a message (with files the member uploaded and hasn't
// sent yet). With message retention 0 nothing is stored: the message only
// goes to who's connected, with id 0.
func (s *Store) AddMessage(m Member, roomID int64, text string, fileIDs []string, replyTo int64) (Message, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxMessage && !(isLocked(text) && len(text) <= maxLocked) {
		return Message{}, fmt.Errorf("messages are up to %d characters", maxMessage)
	}
	if !s.roomExists(roomID) {
		return Message{}, errNotFound
	}
	if !s.CanAccess(m, roomID) {
		return Message{}, errLocked
	}
	reply, err := s.replyTo(roomID, replyTo)
	if err != nil {
		return Message{}, err
	}
	msg := Message{RoomID: roomID, MemberID: m.ID, Member: m.Name, Text: text, At: time.Now().UnixMilli(), Files: []FileInfo{}, ReplyTo: reply, Reactions: []Reaction{}, Everyone: s.canIn(m, roomID, PermMentionEveryone)}
	for _, id := range fileIDs {
		var f FileInfo
		if err := s.db.QueryRow(`SELECT id, name, type, size, fkey FROM files WHERE id = ? AND member_id = ? AND message_id IS NULL AND stored != 'wait'`,
			id, m.ID).Scan(&f.ID, &f.Name, &f.Type, &f.Size, &f.Key); err != nil {
			return Message{}, fmt.Errorf("an attached file is gone; attach it again")
		}
		msg.Files = append(msg.Files, f)
	}
	if text == "" && len(msg.Files) == 0 {
		return Message{}, errors.New("an empty message")
	}
	if reply > 0 { // the quote goes out with the new message
		one := []Message{msg}
		if err := s.fill(one); err != nil {
			return Message{}, err
		}
		msg = one[0]
	}
	if s.Settings().messageRetention() == 0 {
		return msg, nil
	}
	r, err := s.db.Exec(`INSERT INTO messages (room_id, member_id, text, at, reply_to) VALUES (?, ?, ?, ?, ?)`, roomID, m.ID, text, msg.At, reply)
	if err != nil {
		return Message{}, err
	}
	msg.ID, _ = r.LastInsertId()
	for _, f := range msg.Files {
		if _, err := s.db.Exec(`UPDATE files SET message_id = ? WHERE id = ?`, msg.ID, f.ID); err != nil {
			return Message{}, err
		}
	}
	return msg, nil
}

// EditMessage changes the text of a member's own message.
func (s *Store) EditMessage(m Member, id int64, text string) (Message, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxMessage && !(isLocked(text) && len(text) <= maxLocked) {
		return Message{}, fmt.Errorf("messages are up to %d characters", maxMessage)
	}
	msg, err := s.message(id)
	if err != nil {
		return Message{}, err
	}
	if msg.MemberID != m.ID {
		return Message{}, errNotYours
	}
	if text == "" && len(msg.Files) == 0 {
		return Message{}, errors.New("an empty message; delete it instead")
	}
	msg.Text, msg.Edited = text, time.Now().UnixMilli()
	_, err = s.db.Exec(`UPDATE messages SET text = ?, edited = ? WHERE id = ?`, msg.Text, msg.Edited, id)
	return msg, err
}

// managesMessages: whether m deletes others' messages in a room: only where
// they can go in themselves.
func (s *Store) managesMessages(m Member, room int64) bool {
	return s.CanAccess(m, room) && s.canIn(m, room, PermManageMessages)
}

// DeleteMessage removes a message (the member's own, or anyone's for the
// owner and admins) with its files.
func (s *Store) DeleteMessage(m Member, id int64) (Message, error) {
	msg, err := s.message(id)
	if err != nil {
		return Message{}, err
	}
	if msg.MemberID != m.ID && !s.managesMessages(m, msg.RoomID) {
		return Message{}, errNotYours
	}
	files, err := s.fileIDs(`SELECT id FROM files WHERE message_id = ?`, id)
	if err != nil {
		return Message{}, err
	}
	if _, err := s.db.Exec(`DELETE FROM files WHERE message_id = ?; DELETE FROM reactions WHERE message_id = ?; DELETE FROM polls WHERE message_id = ?; DELETE FROM poll_votes WHERE message_id = ?; DELETE FROM messages WHERE id = ?`, id, id, id, id, id); err != nil {
		return Message{}, err
	}
	s.removeFiles(files)
	return msg, nil
}

func (s *Store) message(id int64) (Message, error) {
	msgs, err := s.messages(`WHERE m.id = ?`, id)
	if err != nil {
		return Message{}, err
	}
	if len(msgs) == 0 {
		return Message{}, errNotFound
	}
	return msgs[0], nil
}

// History is up to limit messages in a room before message id `before`
// (0: the newest), oldest first.
func (s *Store) History(roomID, before int64, limit int) ([]Message, error) {
	if before <= 0 {
		before = 1 << 62
	}
	msgs, err := s.messages(`WHERE m.room_id = ? AND m.id < ? ORDER BY m.id DESC LIMIT ?`, roomID, before, limit)
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, err
}

func (s *Store) messages(where string, args ...any) ([]Message, error) {
	rows, err := s.db.Query(`SELECT m.id, m.room_id, m.member_id, COALESCE(p.name, '?'), m.text, m.at, m.edited, m.reply_to, m.pinned
		FROM messages m LEFT JOIN members p ON p.id = m.member_id `+where, args...)
	if err != nil {
		return nil, err
	}
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.RoomID, &m.MemberID, &m.Member, &m.Text, &m.At, &m.Edited, &m.ReplyTo, &m.Pinned); err != nil {
			rows.Close()
			return nil, err
		}
		m.Files = []FileInfo{}
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	may := map[[2]int64]bool{} // who may mention @everyone, in which room
	for i := range out {
		who := [2]int64{out[i].MemberID, out[i].RoomID}
		if _, known := may[who]; !known {
			m, ok := s.ByID(who[0])
			may[who] = ok && s.canIn(m, who[1], PermMentionEveryone)
		}
		out[i].Everyone = may[who]
		fr, err := s.db.Query(`SELECT id, name, type, size, fkey FROM files WHERE message_id = ? ORDER BY at`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for fr.Next() {
			var f FileInfo
			if err := fr.Scan(&f.ID, &f.Name, &f.Type, &f.Size, &f.Key); err == nil {
				out[i].Files = append(out[i].Files, f)
			}
		}
		fr.Close()
	}
	return out, s.fill(out)
}

var errNoAttach = errors.New("you can't attach files here")

// mayUpload: whether m may send a file for a room (its chat, or its Files),
// asked before anything is sent. room 0: not said.
func (s *Store) mayUpload(m Member, room int64) bool {
	const any = PermAttach | PermAddShelf | PermManageShelf
	return (room == 0 || s.CanAccess(m, room)) && s.roomPerms(m, room)&any != 0
}

// AddFile stores an upload (not yet sent with a message).
func (s *Store) AddFile(m Member, name, typ string, body io.Reader, max int64) (FileInfo, error) {
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if name == "" || name == "." || name == "/" || (utf8.RuneCountInString(name) > 200 && !isLocked(name)) || len(name) > 4000 {
		name = "file"
	}
	if typ == "" || len(typ) > 100 {
		typ = "application/octet-stream"
	}
	f := FileInfo{ID: randomToken(18), Name: name, Type: typ}
	path := filepath.Join(s.dir, "files", f.ID)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return FileInfo{}, err
	}
	n, err := io.Copy(out, io.LimitReader(body, max+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = fmt.Errorf("files are up to %d MB on this server", max>>20)
	}
	if err != nil {
		os.Remove(path)
		return FileInfo{}, err
	}
	f.Size = n
	if err := s.roomFor(n); err != nil {
		os.Remove(path)
		return FileInfo{}, err
	}
	if _, err := s.db.Exec(`INSERT INTO files (id, member_id, name, type, size, at) VALUES (?, ?, ?, ?, ?, ?)`,
		f.ID, m.ID, f.Name, f.Type, f.Size, time.Now().Unix()); err != nil {
		os.Remove(path)
		return FileInfo{}, err
	}
	return f, nil
}

// File finds a file that was sent with a message, or is kept in a room's files.
func (s *Store) File(id string) (FileInfo, string, error) {
	var f FileInfo
	err := s.db.QueryRow(`SELECT id, name, type, size, fkey, stored, shelf FROM files WHERE id = ? AND (message_id IS NOT NULL OR shelf != 0)`, id).
		Scan(&f.ID, &f.Name, &f.Type, &f.Size, &f.Key, &f.stored, &f.shelf)
	if errors.Is(err, sql.ErrNoRows) {
		return f, "", errNotFound
	}
	return f, filepath.Join(s.dir, "files", f.ID), err
}

func (s *Store) fileIDs(q string, args ...any) ([]string, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func (s *Store) removeFiles(ids []string) {
	for _, id := range ids {
		os.Remove(filepath.Join(s.dir, "files", id))
	}
	if s.r2 == nil || len(ids) == 0 {
		return
	}
	// In outside storage too (a file that was never there costs one request).
	go func() {
		for _, id := range ids {
			s.removeOutside(s.r2.object(id))
		}
	}()
}

// removeOutside deletes a stored object; one that fails is tried again in
// an hour (Cleanup), so nothing is left behind to pay for.
func (s *Store) removeOutside(object string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.r2.remove(ctx, s.r2.bucket, object); err != nil {
		log.Printf("files: couldn't remove %s from storage (trying again in an hour): %v", object, err)
		s.db.Exec(`INSERT OR IGNORE INTO r2_trash (object, at) VALUES (?, ?)`, object, time.Now().Unix())
		return false
	}
	s.db.Exec(`DELETE FROM r2_trash WHERE object = ?`, object)
	return true
}

// Files sent straight to outside storage (DESIGN.md 16.28). maxWaiting:
// uploads one member can have on the way at once.
const maxWaiting = 20

// NewOutsideFile makes a place for an upload the app sends straight to
// storage, encrypted with the key made here: the file and how many bytes
// the storage must get.
func (s *Store) NewOutsideFile(m Member, name, typ string, size, max int64) (FileInfo, error) {
	if s.r2 == nil {
		return FileInfo{}, errNotFound
	}
	if size < 0 || size > max {
		return FileInfo{}, fmt.Errorf("files are up to %d MB on this server", max>>20)
	}
	if err := s.roomFor(size); err != nil {
		return FileInfo{}, err
	}
	var waiting int
	s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE member_id = ? AND stored = 'wait'`, m.ID).Scan(&waiting)
	if waiting >= maxWaiting {
		return FileInfo{}, errors.New("too many uploads at once: wait for some to finish")
	}
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if name == "" || name == "." || name == "/" || (utf8.RuneCountInString(name) > 200 && !isLocked(name)) || len(name) > 4000 {
		name = "file"
	}
	if typ == "" || len(typ) > 100 {
		typ = "application/octet-stream"
	}
	f := FileInfo{ID: randomToken(18), Name: name, Type: typ, Size: size, Key: newFileKey(), stored: "wait"}
	if s.locked() {
		f.Key = "" // the app makes the key, and keeps it from us (vault.go)
	}
	_, err := s.db.Exec(`INSERT INTO files (id, member_id, name, type, size, at, stored, fkey) VALUES (?, ?, ?, ?, ?, ?, 'wait', ?)`,
		f.ID, m.ID, f.Name, f.Type, f.Size, time.Now().Unix(), f.Key)
	return f, err
}

// FinishOutsideFile: the app says its upload is done; the storage must hold
// exactly the encrypted size, or the upload is thrown away.
func (s *Store) FinishOutsideFile(ctx context.Context, m Member, id string) (FileInfo, error) {
	var f FileInfo
	err := s.db.QueryRow(`SELECT id, name, type, size, fkey FROM files WHERE id = ? AND member_id = ? AND stored = 'wait'`, id, m.ID).
		Scan(&f.ID, &f.Name, &f.Type, &f.Size, &f.Key)
	if err != nil || s.r2 == nil {
		return FileInfo{}, errNotFound
	}
	n, err := s.r2.size(ctx, s.r2.object(id))
	if err != nil {
		return FileInfo{}, fmt.Errorf("couldn't check the upload: %v", err)
	}
	if n != efileSize(f.Size) {
		s.db.Exec(`DELETE FROM files WHERE id = ?`, id)
		s.removeFiles([]string{id})
		return FileInfo{}, errors.New("the upload didn't arrive whole: send it again")
	}
	if _, err := s.db.Exec(`UPDATE files SET stored = 'r2' WHERE id = ?`, id); err != nil {
		return FileInfo{}, err
	}
	f.stored = "r2"
	return f, nil
}

// Cleanup applies the retention settings; it returns the ids of messages
// it removed, so apps can drop them.
func (s *Store) Cleanup(now time.Time) ([]Message, error) {
	st := s.Settings()
	var gone []Message
	if days := st.messageRetention(); days > 0 {
		cut := now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
		old, err := s.messages(`WHERE m.at < ?`, cut)
		if err != nil {
			return nil, err
		}
		for _, m := range old {
			files, _ := s.fileIDs(`SELECT id FROM files WHERE message_id = ?`, m.ID)
			if _, err := s.db.Exec(`DELETE FROM files WHERE message_id = ?; DELETE FROM reactions WHERE message_id = ?; DELETE FROM polls WHERE message_id = ?; DELETE FROM poll_votes WHERE message_id = ?; DELETE FROM messages WHERE id = ?`, m.ID, m.ID, m.ID, m.ID, m.ID); err != nil {
				return gone, err
			}
			s.removeFiles(files)
			gone = append(gone, m)
		}
	}
	drop := func(q string, args ...any) error {
		ids, err := s.fileIDs(q, args...)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := s.db.Exec(`DELETE FROM files WHERE id = ?`, id); err != nil {
				return err
			}
		}
		s.removeFiles(ids)
		return nil
	}
	// Deletes in outside storage that failed before.
	if s.r2 != nil {
		objs, _ := s.fileIDs(`SELECT object FROM r2_trash`)
		for _, o := range objs {
			s.removeOutside(o)
		}
	}
	// Uploads never sent, after an hour and the time they may take on a slow
	// line (25 KB a second): a big one may still be on its way.
	if err := drop(`SELECT id FROM files WHERE message_id IS NULL AND shelf = 0 AND at + size / 25000 < ?`, now.Add(-time.Hour).Unix()); err != nil {
		return gone, err
	}
	if days := st.fileRetention(); days > 0 {
		if err := drop(`SELECT id FROM files WHERE shelf = 0 AND at < ?`, now.Add(-time.Duration(days)*24*time.Hour).Unix()); err != nil {
			return gone, err
		}
	}
	s.vaultTidy(now)
	return gone, s.trimStorage()
}

// trimStorage: over the storage limit, the oldest chat files go first. Those
// kept in rooms' files (shelf.go) never go by themselves.
func (s *Store) trimStorage() error {
	for total, limit := s.filesSize(), s.Settings().maxStorage(); total > limit; {
		var id string
		var size int64
		if err := s.db.QueryRow(`SELECT id, size FROM files WHERE shelf = 0 ORDER BY at, id LIMIT 1`).Scan(&id, &size); err != nil {
			break // (only what stays is left)
		}
		if _, err := s.db.Exec(`DELETE FROM files WHERE id = ?`, id); err != nil {
			return err
		}
		s.removeFiles([]string{id})
		total -= size
	}
	return nil
}

// chatRoutes adds the history and file endpoints.
func chatRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	mux.HandleFunc("GET /api/rooms/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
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
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 || limit > 100 {
			limit = 50
		}
		msgs, err := store.History(id, before, limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, pollsSeenBy(msgs, m.ID))
	})
	mux.HandleFunc("POST /api/files", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.URL.Query().Get("room"), 10, 64)
		if !store.mayUpload(m, room) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errNoAttach.Error()})
			return
		}
		max := store.Settings().maxFile()
		f, err := store.AddFile(m, r.URL.Query().Get("name"), r.Header.Get("Content-Type"), http.MaxBytesReader(w, r.Body, max+1), max)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		store.use.fileUp.Add(f.Size)
		writeJSON(w, http.StatusOK, f)
	})
	// Files sent straight to outside storage, encrypted by the app
	// (DESIGN.md 16.28). A server without it answers 404: the app sends the
	// file here instead (POST /api/files).
	mux.HandleFunc("POST /api/files/new", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		if store.r2 == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "this server keeps files itself"})
			return
		}
		var req struct {
			Name string `json:"name"`
			Type string `json:"type"`
			Size int64  `json:"size"`
			Room int64  `json:"room"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		if !store.mayUpload(m, req.Room) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errNoAttach.Error()})
			return
		}
		f, err := store.NewOutsideFile(m, req.Name, req.Type, req.Size, store.Settings().maxFile())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		size := efileSize(f.Size)
		writeJSON(w, http.StatusOK, map[string]any{"file": f, "size": size,
			"url": store.r2.presign(http.MethodPut, store.r2.bucket, store.r2.object(f.ID), 15*time.Minute, size, time.Now())})
	})
	mux.HandleFunc("POST /api/files/{id}/done", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		f, err := store.FinishOutsideFile(r.Context(), m, r.PathValue("id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		store.use.fileUp.Add(f.Size)
		writeJSON(w, http.StatusOK, f)
	})
	// A member's link to fetch a file from outside storage, for 10 minutes.
	mux.HandleFunc("GET /api/files/{id}/link", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		f, _, err := store.File(r.PathValue("id"))
		if err == nil && f.shelf != 0 && !store.seesShelfFile(m, f.shelf) {
			err = errNotFound
		}
		if err != nil || f.stored != "r2" || store.r2 == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "this file is gone (files are kept for a while, then removed)"})
			return
		}
		store.use.fileDown.Add(f.Size)
		writeJSON(w, http.StatusOK, map[string]any{"size": efileSize(f.Size),
			"url": store.r2.presign(http.MethodGet, store.r2.bucket, store.r2.object(f.ID), 10*time.Minute, -1, time.Now())})
	})
	mux.HandleFunc("GET /api/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, path, err := store.File(r.PathValue("id"))
		if err != nil {
			http.Error(w, "this file is gone (files are kept for a while, then removed)", http.StatusNotFound)
			return
		}
		if f.stored == "r2" && store.r2 != nil { // (encrypted: only the apps can read it)
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, store.r2.presign(http.MethodGet, store.r2.bucket, store.r2.object(f.ID), 10*time.Minute, -1, time.Now()), http.StatusFound)
			return
		}
		// Common pictures, audio and video are shown in place; everything else
		// is a download, never run or rendered by the app.
		typ, disp := "application/octet-stream", "attachment"
		switch f.Type {
		case "image/png", "image/jpeg", "image/gif", "image/webp",
			// Audio and video play in the chat (and can be skipped through:
			// ServeFile answers range requests).
			"audio/mpeg", "audio/mp3", "audio/ogg", "audio/wav", "audio/x-wav", "audio/wave", "audio/mp4", "audio/x-m4a",
			"audio/aac", "audio/flac", "audio/x-flac", "audio/webm", "audio/opus", "video/mp4", "video/webm", "video/ogg":
			typ, disp = f.Type, "inline"
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename*=UTF-8''%s", disp, urlEscape(f.Name)))
		w.Header().Set("Cache-Control", "private, max-age=86400")
		cw := &countingWriter{ResponseWriter: w}
		http.ServeFile(cw, r, path)
		store.use.fileDown.Add(cw.n)
	})
	go func() {
		for range time.Tick(time.Hour) {
			gone, err := store.Cleanup(time.Now())
			if err != nil {
				log.Printf("cleanup: %v", err)
			}
			for _, m := range gone {
				hub.toRoom(m.RoomID, encode(map[string]any{"type": "message-delete", "id": m.ID, "room_id": m.RoomID}))
			}
		}
	}()
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
