package main

// A room's files (DESIGN.md 16.53, the "files" module): folders and files
// that stay until someone deletes them. The files themselves are kept as
// the chat's are (chat.go: on this disk, or encrypted in outside storage,
// straight from and to the apps); here is only what's where.
//
// They count against the server's one storage limit. Chat files make room
// for them, the oldest first, once whoever adds one has said so; files here
// never make room for anything: what doesn't fit beside them is refused.
//
//	GET  /api/shelf/ROOM?folder=ID   what's in a folder (0: the top)
//	GET  /api/shelf/ROOM/kept        all that goes when the room is deleted
//	POST /api/shelf/ROOM             {"op": "fit", "folder", "sizes"}       would these fit?
//	                                 {"op": "add", "folder", "files", "push"}  uploaded files go in
//	                                 {"op": "folder", "folder", "name"}     a new folder in it
//	                                 {"op": "rename", "id", "name"}  {"op": "move", "id", "folder"}
//	                                 {"op": "remove", "id"}  {"op": "perms", "id", "see", "put"}

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// shelfItem is a folder (no file) or a file in one.
type shelfItem struct {
	ID     int64     `json:"id"`
	Name   string    `json:"name"`
	Folder bool      `json:"folder,omitempty"`
	File   *FileInfo `json:"file,omitempty"`
	By     int64     `json:"by"`
	At     int64     `json:"at"`              // seconds
	Count  int       `json:"count,omitempty"` // what's in a folder, directly
	Mine   bool      `json:"mine,omitempty"`  // the viewer may rename, move and remove it
	See    []int64   `json:"see"`             // only these roles see it (none: as the folder above)
	Put    []int64   `json:"put"`             // only these roles add to it

	room, parent int64
	fileID       string
}

func (s *Store) initShelf() error {
	for _, q := range []string{
		`ALTER TABLE rooms ADD COLUMN has_files INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE files ADD COLUMN shelf INTEGER NOT NULL DEFAULT 0`, // the entry it's kept for (0: a chat file)
	} {
		if _, err := s.db.Exec(q); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS shelf (
		id INTEGER PRIMARY KEY, room_id INTEGER NOT NULL, parent INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL, file_id TEXT NOT NULL DEFAULT '', member_id INTEGER NOT NULL, at INTEGER NOT NULL,
		see TEXT NOT NULL DEFAULT '', put TEXT NOT NULL DEFAULT '');
		CREATE INDEX IF NOT EXISTS shelf_place ON shelf(room_id, parent);
		CREATE INDEX IF NOT EXISTS files_shelf ON files(shelf)`)
	return err
}

func (s *Store) hasFiles(room int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT has_files FROM rooms WHERE id = ?`, room).Scan(&n)
	return n == 1 && s.hasModule("files")
}

// setRoomFiles gives a room its files tab, or takes it away: only an empty
// one, so nobody loses what was meant to stay.
func (s *Store) setRoomFiles(by Member, room int64, on bool) error {
	if !s.hasModule("files") {
		return errors.New("this server doesn't have files on: its owner can (the server's settings, Modules)")
	}
	if !s.roomExists(room) || !s.managesShelf(by, room) {
		return errors.New("only the room's owner, or someone who manages files, adds or removes its files")
	}
	var temporary int
	var private string
	_ = s.db.QueryRow(`SELECT temporary, private FROM rooms WHERE id = ?`, room).Scan(&temporary, &private)
	if on && (temporary == 1 || private == "dm") {
		return errors.New("files are kept for good: a room that disappears when everyone has left can't have them")
	}
	if !on {
		if n := s.shelfCount(room); n > 0 {
			return fmt.Errorf("there are files in it (%d): delete them first", n)
		}
		if _, err := s.db.Exec(`DELETE FROM shelf WHERE room_id = ?`, room); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`UPDATE rooms SET has_files = ? WHERE id = ?`, on, room)
	return err
}

// shelfCount: how many files a room keeps.
func (s *Store) shelfCount(room int64) (n int) {
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM shelf WHERE room_id = ? AND file_id != ''`, room).Scan(&n)
	return
}

func (s *Store) managesShelf(m Member, room int64) bool {
	return s.canChangeRoom(m, room) || s.canIn(m, room, PermManageShelf)
}

func roleList(s string) []int64 {
	out := []int64{}
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

func roleText(l []int64) string {
	if len(l) == 0 {
		return ""
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// knownRoles: those of l there still are. When none is, the folder isn't
// open to everyone all of a sudden: it's for nobody ([0]) but those who
// manage files, until one of them says whom it's for.
func (s *Store) knownRoles(l []int64) []int64 {
	out := []int64{}
	for _, id := range l {
		var n int
		if _ = s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE id = ?`, id).Scan(&n); n > 0 {
			out = append(out, id)
		}
	}
	if len(l) > 0 && len(out) == 0 {
		return []int64{0}
	}
	return out
}

func (s *Store) shelfItem(id int64) (shelfItem, error) {
	var it shelfItem
	var see, put string
	err := s.db.QueryRow(`SELECT id, room_id, parent, name, file_id, member_id, at, see, put FROM shelf WHERE id = ?`, id).
		Scan(&it.ID, &it.room, &it.parent, &it.Name, &it.fileID, &it.By, &it.At, &see, &put)
	if errors.Is(err, sql.ErrNoRows) {
		return it, errors.New("that's gone")
	}
	it.Folder, it.See, it.Put = it.fileID == "", roleList(see), roleList(put)
	return it, err
}

// shelfPlace is a folder with all those it's in, and what m may do there.
type shelfPlace struct {
	path   []shelfItem // from the top; empty at the top itself
	see    bool
	put    bool
	manage bool
}

func (s *Store) shelfPlace(m Member, room, folder int64) (shelfPlace, error) {
	p := shelfPlace{see: true}
	if !s.hasFiles(room) {
		return p, errors.New("this room has no files tab")
	}
	if !s.CanAccess(m, room) || !s.canIn(m, room, PermView) {
		return p, errLocked
	}
	p.manage = s.managesShelf(m, room)
	for id := folder; id != 0 && len(p.path) < 100; {
		it, err := s.shelfItem(id)
		if err != nil || !it.Folder || it.room != room {
			return p, errors.New("that folder is gone")
		}
		p.path = append([]shelfItem{it}, p.path...)
		id = it.parent
	}
	mine := s.rolesOf(m.ID)
	among := func(roles []int64) bool {
		return len(roles) == 0 || slices.ContainsFunc(roles, func(r int64) bool { return slices.Contains(mine, r) })
	}
	p.put = s.canIn(m, room, PermAddShelf)
	for _, f := range p.path {
		p.see = p.see && among(f.See)
	}
	for i := len(p.path) - 1; i >= 0; i-- { // the nearest that says who adds
		if len(p.path[i].Put) > 0 {
			p.put = p.put && among(p.path[i].Put)
			break
		}
	}
	if p.manage {
		p.see, p.put = true, true
	}
	p.put = p.put && p.see
	if !p.see {
		return p, errors.New("that folder isn't for you")
	}
	return p, nil
}

// seesShelfFile: whether m may fetch a file kept here (its link: chat.go).
func (s *Store) seesShelfFile(m Member, shelf int64) bool {
	it, err := s.shelfItem(shelf)
	if err != nil {
		return false
	}
	_, err = s.shelfPlace(m, it.room, it.parent)
	return err == nil
}

// shelfList: what m sees in a folder.
func (s *Store) shelfList(m Member, room, folder int64) (map[string]any, error) {
	p, err := s.shelfPlace(m, room, folder)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT x.id, x.name, x.file_id, x.member_id, x.at, x.see, x.put,
		(SELECT COUNT(*) FROM shelf y WHERE y.parent = x.id AND x.file_id = ''),
		COALESCE(f.type, ''), COALESCE(f.size, 0), COALESCE(f.fkey, '')
		FROM shelf x LEFT JOIN files f ON f.id = x.file_id WHERE x.room_id = ? AND x.parent = ?
		ORDER BY x.file_id != '', x.name COLLATE NOCASE`, room, folder)
	if err != nil {
		return nil, err
	}
	items := []shelfItem{}
	for rows.Next() {
		var it shelfItem
		var see, put string
		var f FileInfo
		if err := rows.Scan(&it.ID, &it.Name, &it.fileID, &it.By, &it.At, &see, &put, &it.Count, &f.Type, &f.Size, &f.Key); err != nil {
			rows.Close()
			return nil, err
		}
		it.Folder, it.See, it.Put = it.fileID == "", roleList(see), roleList(put)
		if !it.Folder {
			f.ID, f.Name = it.fileID, it.Name
			it.File = &f
		}
		items = append(items, it)
	}
	rows.Close()
	mine := s.rolesOf(m.ID)
	shown := items[:0]
	for _, it := range items {
		if !p.manage && len(it.See) > 0 && !slices.ContainsFunc(it.See, func(r int64) bool { return slices.Contains(mine, r) }) {
			continue
		}
		it.Mine = p.manage || it.By == m.ID && (!it.Folder || it.Count == 0)
		shown = append(shown, it)
	}
	way := []map[string]any{}
	for _, f := range p.path {
		way = append(way, map[string]any{"id": f.ID, "name": f.Name})
	}
	kept, chat := s.kept()
	return map[string]any{"folder": folder, "path": way, "items": shown, "put": p.put, "manage": p.manage,
		"space": map[string]int64{"limit": s.Settings().maxStorage(), "kept": kept, "chat": chat}}, nil
}

// kept: bytes of files that stay (all rooms'), and of the chats'.
func (s *Store) kept() (shelf, chat int64) {
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(CASE WHEN shelf != 0 THEN size END), 0), COALESCE(SUM(CASE WHEN shelf = 0 THEN size END), 0) FROM files`).Scan(&shelf, &chat)
	return
}

type noRoom struct{ need, left int64 }

func (e noRoom) Error() string {
	return fmt.Sprintf("there isn't room for it: %s are free beside the files that stay, and this takes %s. Delete something, or the server's owner gives it more storage", human(max(0, e.left)), human(e.need))
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	}
}

// fits: whether need more bytes can stay here: an error when not even
// without any chat file, else how many chat files have to go for it and
// their bytes. have: bytes of it that are uploaded already.
func (s *Store) fits(need, have int64) (files int, bytes int64, err error) {
	limit := s.Settings().maxStorage()
	kept, chat := s.kept()
	if kept+need > limit {
		return 0, 0, noRoom{need, limit - kept}
	}
	return s.oldest(kept + chat - have + need - limit)
}

// roomFor: an error when need more bytes don't fit even without any chat
// file: a file sent in the chat would be gone again at the next clean-up.
func (s *Store) roomFor(need int64) error {
	limit := s.Settings().maxStorage()
	if kept, _ := s.kept(); kept+need > limit {
		return noRoom{need, limit - kept}
	}
	return nil
}

// oldest: how many of the oldest chat files make up over bytes, and theirs.
func (s *Store) oldest(over int64) (files int, bytes int64, err error) {
	if over <= 0 {
		return 0, 0, nil
	}
	rows, err := s.db.Query(`SELECT size FROM files WHERE shelf = 0 AND message_id IS NOT NULL ORDER BY at, id`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for bytes < over && rows.Next() {
		var n int64
		if rows.Scan(&n) == nil {
			files++
			bytes += n
		}
	}
	return files, bytes, rows.Err()
}

func shelfName(name string) (string, error) {
	if isLocked(name) && len(name) < 4000 { // (the apps lock it: vault.go)
		return name, nil
	}
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name))
	if name == "" || name == "." || name == ".." || utf8.RuneCountInString(name) > 200 {
		return "", errors.New("a name is 1 to 200 characters")
	}
	return name, nil
}

// freeName: name, or "name (2)" when the folder has one already.
func (s *Store) freeName(room, folder int64, name string, but int64) string {
	if isLocked(name) {
		return name // (which names are taken is for the apps to see)
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base, ext = name, ""
	}
	try := name
	for i := 2; i < 10000; i++ {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM shelf WHERE room_id = ? AND parent = ? AND name = ? COLLATE NOCASE AND id != ?`, room, folder, try, but).Scan(&n)
		if n == 0 {
			break
		}
		try = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
	return try
}

type pushNeeded struct {
	files int
	bytes int64
}

func (e pushNeeded) Error() string { return "the oldest chat files have to go for it" }

// shelfAdd puts files m has uploaded into a folder. push: whoever adds them
// has said the oldest chat files may go.
func (s *Store) shelfAdd(m Member, room, folder int64, ids []string, push bool) error {
	p, err := s.shelfPlace(m, room, folder)
	if err != nil {
		return err
	}
	if !p.put {
		return errors.New("you can't add files here")
	}
	var fs []FileInfo
	var need int64
	for _, id := range ids {
		var f FileInfo
		if err := s.db.QueryRow(`SELECT id, name, size FROM files WHERE id = ? AND member_id = ? AND message_id IS NULL AND shelf = 0 AND stored != 'wait'`, id, m.ID).
			Scan(&f.ID, &f.Name, &f.Size); err != nil {
			return errors.New("that upload is gone: send the file again")
		}
		if s.locked() && !isLocked(f.Name) {
			return errNotLocked
		}
		fs = append(fs, f)
		need += f.Size
	}
	n, bytes, err := s.fits(need, need)
	if err != nil {
		return err
	}
	if n > 0 && !push {
		return pushNeeded{n, bytes}
	}
	for _, f := range fs {
		name, err := shelfName(f.Name)
		if err != nil {
			name = "file"
		}
		r, err := s.db.Exec(`INSERT INTO shelf (room_id, parent, name, file_id, member_id, at) VALUES (?, ?, ?, ?, ?, ?)`,
			room, folder, s.freeName(room, folder, name, 0), f.ID, m.ID, time.Now().Unix())
		if err != nil {
			return err
		}
		id, _ := r.LastInsertId()
		if _, err := s.db.Exec(`UPDATE files SET shelf = ? WHERE id = ?`, id, f.ID); err != nil {
			return err
		}
	}
	if n > 0 {
		return s.trimStorage()
	}
	return nil
}

// shelfFolder makes one.
func (s *Store) shelfFolder(m Member, room, folder int64, name string) (int64, error) {
	p, err := s.shelfPlace(m, room, folder)
	if err != nil {
		return 0, err
	}
	if !p.put {
		return 0, errors.New("you can't make folders here")
	}
	if name, err = shelfName(name); err != nil {
		return 0, err
	}
	r, err := s.db.Exec(`INSERT INTO shelf (room_id, parent, name, member_id, at) VALUES (?, ?, ?, ?, ?)`,
		room, folder, s.freeName(room, folder, name, 0), m.ID, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// shelfOwn: an entry m may change: their own, or any when they manage the
// room's files. (A folder of theirs only while it's empty: what others put
// in it isn't theirs.)
func (s *Store) shelfOwn(m Member, room, id int64) (shelfItem, shelfPlace, error) {
	it, err := s.shelfItem(id)
	if err != nil || it.room != room {
		return it, shelfPlace{}, errors.New("that's gone")
	}
	p, err := s.shelfPlace(m, room, it.parent)
	if err != nil {
		return it, p, err
	}
	if it.Folder {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM shelf WHERE parent = ?`, id).Scan(&it.Count)
	}
	if !p.manage && (it.By != m.ID || it.Folder && it.Count > 0) {
		return it, p, errors.New("only whoever added it, or those who manage files, can do that")
	}
	return it, p, nil
}

func (s *Store) shelfRename(m Member, room, id int64, name string) (int64, error) {
	it, _, err := s.shelfOwn(m, room, id)
	if err != nil {
		return 0, err
	}
	if name, err = shelfName(name); err != nil {
		return 0, err
	}
	name = s.freeName(room, it.parent, name, id)
	_, err = s.db.Exec(`UPDATE shelf SET name = ? WHERE id = ?`, name, id)
	s.db.Exec(`UPDATE files SET name = ? WHERE shelf = ?`, name, id) // (what it's saved as)
	return it.parent, err
}

// name: what it's called there ("": as it is), for names only the apps can
// read: they see to it that no two are the same.
func (s *Store) shelfMove(m Member, room, id, folder int64, name string) (int64, error) {
	it, _, err := s.shelfOwn(m, room, id)
	if err != nil {
		return 0, err
	}
	to, err := s.shelfPlace(m, room, folder)
	if err != nil {
		return 0, err
	}
	if !to.put {
		return 0, errors.New("you can't add files there")
	}
	if slices.ContainsFunc(to.path, func(f shelfItem) bool { return f.ID == id }) {
		return 0, errors.New("a folder can't go into itself")
	}
	if name == "" {
		name = it.Name
	} else if name, err = shelfName(name); err != nil {
		return 0, err
	}
	name = s.freeName(room, folder, name, id)
	_, err = s.db.Exec(`UPDATE shelf SET parent = ?, name = ? WHERE id = ?`, folder, name, id)
	s.db.Exec(`UPDATE files SET name = ? WHERE shelf = ?`, name, id)
	return it.parent, err
}

// shelfRemove takes a file out, or a folder with all that's in it.
func (s *Store) shelfRemove(m Member, room, id int64) (int64, error) {
	it, _, err := s.shelfOwn(m, room, id)
	if err != nil {
		return 0, err
	}
	return it.parent, s.shelfDrop(`WITH RECURSIVE t(id) AS (SELECT ? UNION SELECT x.id FROM shelf x JOIN t ON x.parent = t.id) SELECT id FROM t`, id)
}

// shelfDrop removes the entries a query names, and their files.
func (s *Store) shelfDrop(q string, args ...any) error {
	files, err := s.fileIDs(`SELECT id FROM files WHERE shelf != 0 AND shelf IN (`+q+`)`, args...)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM files WHERE shelf != 0 AND shelf IN (`+q+`)`, args...); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM shelf WHERE id IN (`+q+`)`, args...); err != nil {
		return err
	}
	s.removeFiles(files)
	return nil
}

// shelfPerms: which roles see a folder, and which add to it (none: as the
// folder above).
func (s *Store) shelfPerms(m Member, room, id int64, see, put []int64) (int64, error) {
	it, p, err := s.shelfOwn(m, room, id)
	if err != nil {
		return 0, err
	}
	if !p.manage || !it.Folder {
		return 0, errors.New("those who manage files choose who a folder is for")
	}
	_, err = s.db.Exec(`UPDATE shelf SET see = ?, put = ? WHERE id = ?`, roleText(s.knownRoles(see)), roleText(s.knownRoles(put)), id)
	return it.parent, err
}

// keptEntry is one of the files a room keeps, or a folder on the way to one.
type keptEntry struct {
	ID     int64  `json:"id"`
	Parent int64  `json:"parent"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Folder bool   `json:"folder,omitempty"`
}

// keptIn: what goes with a room when it's deleted, for whoever may delete it,
// also with the module off. Someone who may delete a private room but isn't
// in it is told how much there is, not what.
func (s *Store) keptIn(m Member, room int64) (map[string]any, error) {
	if !s.roomExists(room) || !s.canChangeRoom(m, room) {
		return nil, errors.New("only the room's owner, the server's owner and admins delete a room")
	}
	rows, err := s.db.Query(`SELECT x.id, x.parent, x.name, x.file_id = '', COALESCE(f.size, 0) FROM shelf x LEFT JOIN files f ON f.id = x.file_id
		WHERE x.room_id = ? ORDER BY x.name COLLATE NOCASE`, room)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, count, bytes := []keptEntry{}, 0, int64(0)
	for rows.Next() {
		var e keptEntry
		if err := rows.Scan(&e.ID, &e.Parent, &e.Name, &e.Folder, &e.Size); err != nil {
			return nil, err
		}
		if !e.Folder {
			count++
			bytes += e.Size
		}
		list = append(list, e)
	}
	rows.Close()
	out := map[string]any{"count": count, "bytes": bytes}
	if s.CanAccess(m, room) {
		out["entries"] = list
	}
	return out, nil
}

func shelfRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	fail := func(w http.ResponseWriter, err error) {
		out := map[string]any{"error": err.Error()}
		var p pushNeeded
		if errors.As(err, &p) {
			out["push"] = map[string]any{"files": p.files, "bytes": p.bytes}
		}
		writeJSON(w, http.StatusBadRequest, out)
	}
	mux.HandleFunc("GET /api/shelf/{room}", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.PathValue("room"), 10, 64)
		folder, _ := strconv.ParseInt(r.URL.Query().Get("folder"), 10, 64)
		out, err := store.shelfList(m, room, folder)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/shelf/{room}/kept", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.PathValue("room"), 10, 64)
		out, err := store.keptIn(m, room)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST /api/shelf/{room}", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.PathValue("room"), 10, 64)
		var in struct {
			Op     string   `json:"op"`
			ID     int64    `json:"id"`
			Folder int64    `json:"folder"`
			Name   string   `json:"name"`
			Files  []string `json:"files"`
			Sizes  []int64  `json:"sizes"`
			Push   bool     `json:"push"`
			See    []int64  `json:"see"`
			Put    []int64  `json:"put"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		out, changed := map[string]any{}, []int64{in.Folder}
		var err error
		if (in.Op == "folder" || in.Op == "rename" || in.Op == "move" && in.Name != "") && store.locked() && !isLocked(in.Name) {
			fail(w, errNotLocked)
			return
		}
		switch in.Op {
		case "fit":
			var p shelfPlace
			if p, err = store.shelfPlace(m, room, in.Folder); err == nil && !p.put {
				err = errors.New("you can't add files here")
			}
			var need int64
			for _, n := range in.Sizes {
				need += max(0, n)
			}
			if err == nil {
				var n int
				var bytes int64
				n, bytes, err = store.fits(need, 0)
				out["push"] = map[string]any{"files": n, "bytes": bytes}
			}
			changed = nil
		case "add":
			err = store.shelfAdd(m, room, in.Folder, in.Files, in.Push)
		case "folder":
			out["id"], err = store.shelfFolder(m, room, in.Folder, in.Name)
		case "rename":
			changed[0], err = store.shelfRename(m, room, in.ID, in.Name)
			changed = append(changed, in.ID)
		case "move":
			var from int64
			from, err = store.shelfMove(m, room, in.ID, in.Folder, in.Name)
			changed = append(changed, from)
		case "remove":
			changed[0], err = store.shelfRemove(m, room, in.ID)
			changed = append(changed, in.ID)
		case "perms":
			changed[0], err = store.shelfPerms(m, room, in.ID, in.See, in.Put)
			changed = append(changed, in.ID)
		default:
			err = errors.New("something this server doesn't know")
		}
		if err != nil {
			fail(w, err)
			return
		}
		if changed != nil { // (whoever has one of these open asks again)
			hub.toRoom(room, encode(map[string]any{"type": "shelf-changed", "room_id": room, "folders": changed}))
		}
		writeJSON(w, http.StatusOK, out)
	})
}
