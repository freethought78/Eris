package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func withFiles(t *testing.T, s *Store, owner Member, room int64) {
	t.Helper()
	if err := s.UpdateSettings(func(st *Settings) error { return setModules(st, []string{"files"}) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.moduleFirst(); err != nil {
		t.Fatal(err)
	}
	if err := s.setRoomFiles(owner, room, true); err != nil {
		t.Fatal(err)
	}
}

func upFile(t *testing.T, s *Store, m Member, name string, n int) string {
	t.Helper()
	f, err := s.AddFile(m, name, "text/plain", strings.NewReader(strings.Repeat("x", n)), 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	return f.ID
}

func names(t *testing.T, s *Store, m Member, room, folder int64) string {
	t.Helper()
	l, err := s.shelfList(m, room, folder)
	if err != nil {
		return "(" + err.Error() + ")"
	}
	var out []string
	for _, it := range l["items"].([]shelfItem) {
		n := it.Name
		if it.Folder {
			n += "/"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestShelf(t *testing.T) {
	s, owner, m := chatStore(t)
	third, _, err := s.Join("Third", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if s.setRoomFiles(owner, 1, true) == nil {
		t.Fatal("files with the module off")
	}
	withFiles(t, s, owner, 1)
	id := func(folder int64, name string) int64 {
		var n int64
		s.db.QueryRow(`SELECT id FROM shelf WHERE parent = ? AND name = ?`, folder, name).Scan(&n)
		return n
	}
	// Everyone may add, once it's on; doubles are numbered.
	docs, err := s.shelfFolder(m, 1, 0, " Docs/.. ")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(t, s, m, 1, 0); got != "Docs../" {
		t.Fatalf("a folder's name: %q", got)
	}
	s.shelfRename(m, 1, docs, "Docs")
	for range 2 {
		if err := s.shelfAdd(m, 1, docs, []string{upFile(t, s, m, "a.txt", 100)}, false); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(t, s, third, 1, docs); got != "a (2).txt a.txt" {
		t.Fatalf("in Docs: %q", got)
	}
	// Someone else's upload can't be put in; others don't touch what's yours.
	if s.shelfAdd(third, 1, docs, []string{upFile(t, s, m, "b.txt", 1)}, false) == nil {
		t.Fatal("someone else's upload")
	}
	a := id(docs, "a.txt")
	for what, err := range map[string]error{"rename": second(s.shelfRename(third, 1, a, "z")), "remove": second(s.shelfRemove(third, 1, a)), "move": second(s.shelfMove(third, 1, a, 0, "")), "folder": second(s.shelfRemove(m, 1, docs))} {
		if err == nil {
			t.Fatalf("%s: allowed", what)
		}
	}
	// A folder can't go into itself, nor into another room.
	in, _ := s.shelfFolder(owner, 1, docs, "In")
	if second(s.shelfMove(owner, 1, docs, in, "")) == nil {
		t.Fatal("a folder went into itself")
	}
	// A folder for one role: hidden from others, with all that's in it.
	made, err := s.SaveRole(owner, Role{Name: "Crew"})
	if err != nil {
		t.Fatal(err)
	}
	role := made.ID
	s.db.Exec(`INSERT INTO member_roles (member_id, role_id) VALUES (?, ?)`, m.ID, role)
	secret, _ := s.shelfFolder(owner, 1, 0, "Secret")
	deep, _ := s.shelfFolder(owner, 1, secret, "Deep")
	if err := s.shelfAdd(owner, 1, deep, []string{upFile(t, s, owner, "plan.txt", 5)}, false); err != nil {
		t.Fatal(err)
	}
	if second(s.shelfPerms(m, 1, secret, []int64{role}, nil)) == nil {
		t.Fatal("a member chose who a folder is for")
	}
	if _, err := s.shelfPerms(owner, 1, secret, []int64{role}, nil); err != nil {
		t.Fatal(err)
	}
	plan := id(deep, "plan.txt")
	if got := names(t, s, third, 1, 0) + "|" + names(t, s, third, 1, deep) + "|" + names(t, s, m, 1, deep); got != "Docs/|(that folder isn't for you)|plan.txt" {
		t.Fatalf("a folder for a role: %q", got)
	}
	if s.seesShelfFile(third, plan) || !s.seesShelfFile(m, plan) {
		t.Fatal("its file's link")
	}
	// Only a role adds to it; others see it.
	if _, err := s.shelfPerms(owner, 1, docs, nil, []int64{role}); err != nil {
		t.Fatal(err)
	}
	if s.shelfAdd(third, 1, docs, []string{upFile(t, s, third, "c.txt", 1)}, false) == nil || names(t, s, third, 1, docs) == "" {
		t.Fatal("a folder others only read")
	}
	if err := s.shelfAdd(m, 1, docs, []string{upFile(t, s, m, "c.txt", 1)}, false); err != nil {
		t.Fatal(err)
	}
	// They stay: old ones aren't cleaned up, and the room can't go with them.
	s.db.Exec(`UPDATE files SET at = 1`)
	if _, err := s.Cleanup(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := names(t, s, m, 1, docs); got != "In/ a (2).txt a.txt c.txt" {
		t.Fatalf("after cleaning up: %q", got)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "files", s.fileOf(a))); err != nil {
		t.Fatal("its bytes are gone")
	}
	if _, err := s.CreateRoom(owner, RoomSettings{Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if s.DeleteRoom(1, 0) == nil || s.setRoomFiles(owner, 1, false) == nil || s.UpdateRoom(1, RoomSettings{Name: "Lobby", Temporary: true}) == nil {
		t.Fatal("a room's files went with something else")
	}
	// Taking a folder out takes all in it, bytes too.
	gone := s.fileOf(plan)
	if _, err := s.shelfRemove(owner, 1, secret); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "files", gone)); err == nil || id(deep, "plan.txt") != 0 {
		t.Fatal("a removed folder left something behind")
	}
	if _, err := s.shelfRemove(owner, 1, docs); err != nil {
		t.Fatal(err)
	}
	if err := s.setRoomFiles(owner, 1, false); err != nil {
		t.Fatal(err)
	}
}

func second(_ int64, err error) error { return err }

func (s *Store) fileOf(shelf int64) (id string) {
	_ = s.db.QueryRow(`SELECT file_id FROM shelf WHERE id = ?`, shelf).Scan(&id)
	return
}

// One limit for all: chat files make room, the oldest first, once whoever
// adds has agreed; what stays never does.
func TestShelfSpace(t *testing.T) {
	s, owner, _ := chatStore(t)
	withFiles(t, s, owner, 1)
	const mb = 1 << 20
	s.UpdateSettings(func(st *Settings) error { st.MaxStorageGB = 1; return nil })
	size := func(id string, n int64, at int64) {
		s.db.Exec(`UPDATE files SET size = ?, at = ? WHERE id = ?`, n, at, id)
	}
	var chat []string
	for i := range 3 { // three chat files of 300 MB (as far as the server knows)
		f := upFile(t, s, owner, "chat", 1)
		if _, err := s.AddMessage(owner, 1, "", []string{f}, 0); err != nil {
			t.Fatal(err)
		}
		size(f, 300*mb, int64(10+i))
		chat = append(chat, f)
	}
	if n, _, err := s.fits(100*mb, 0); n != 0 || err != nil {
		t.Fatalf("100 MB beside 900: %d, %v", n, err)
	}
	if n, b, err := s.fits(500*mb, 0); n != 2 || b != 600*mb || err != nil {
		t.Fatalf("500 MB beside 900: %d files, %d, %v", n, b, err)
	}
	big := upFile(t, s, owner, "big", 1)
	size(big, 500*mb, 100)
	var ask pushNeeded
	if err := s.shelfAdd(owner, 1, 0, []string{big}, false); !errors.As(err, &ask) || ask.files != 2 {
		t.Fatalf("without asking: %v", err)
	}
	if err := s.shelfAdd(owner, 1, 0, []string{big}, true); err != nil {
		t.Fatal(err)
	}
	left := func(id string) bool { _, _, err := s.File(id); return err == nil }
	if left(chat[0]) || left(chat[1]) || !left(chat[2]) || !left(big) {
		t.Fatal("not the oldest chat files made room")
	}
	// Too big beside what stays: refused, whatever the chat has.
	var no noRoom
	if _, _, err := s.fits(600*mb, 0); !errors.As(err, &no) || !strings.Contains(err.Error(), "524.0 MB") {
		t.Fatalf("600 MB beside 500 that stay: %v", err)
	}
	// Over the limit by the chat alone: what stays isn't touched.
	s.UpdateSettings(func(st *Settings) error { st.MaxStorageGB = 1; return nil })
	size(chat[2], 900*mb, 200)
	if _, err := s.Cleanup(time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	if left(chat[2]) || !left(big) {
		t.Fatal("what stays went, or the chat didn't make room")
	}
}

func TestShelfOverHTTP(t *testing.T) {
	s, owner, _ := chatStore(t)
	h := newHub(s)
	srv := httptest.NewServer(routes(s, h))
	defer srv.Close()
	withFiles(t, s, owner, 1)
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Visitor"})
	tok := pl["token"].(string)
	c := dial(t, srv, tok)
	c.next("hello")
	code, out := post(t, srv.URL+"/api/shelf/1", tok, map[string]any{"op": "folder", "folder": 0, "name": "Maps"})
	if code != 200 || out["id"].(float64) == 0 {
		t.Fatalf("%d %v", code, out)
	}
	if ch := c.next("shelf-changed"); ch["folders"].([]any)[0].(float64) != 0 {
		t.Fatalf("told: %v", ch)
	}
	if code, out = post(t, srv.URL+"/api/shelf/1", tok, map[string]any{"op": "fit", "folder": 0, "sizes": []int64{1 << 50}}); code != 400 || !strings.Contains(out["error"].(string), "there isn't room") {
		t.Fatalf("too big: %d %v", code, out)
	}
	if code, _ = post(t, srv.URL+"/api/shelf/1", "nobody", map[string]any{"op": "fit"}); code != 401 {
		t.Fatalf("a stranger: %d", code)
	}
}

// memStorage stands in for outside storage: it keeps what's put, in memory.
func memStorage(t *testing.T, s *Store) (has func() int) {
	t.Helper()
	var mu sync.Mutex
	kept := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		b, ok := kept[r.URL.Path]
		switch {
		case r.Method == http.MethodPut:
			kept[r.URL.Path], _ = io.ReadAll(r.Body)
		case r.Method == http.MethodDelete:
			delete(kept, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
			if r.Method == http.MethodGet {
				w.Write(b)
			}
		}
	}))
	t.Cleanup(srv.Close)
	ep, _ := url.Parse(srv.URL)
	s.r2 = &r2Store{endpoint: ep, bucket: "f", keyID: "k", secret: "s", region: "auto", prefix: "P", client: srv.Client()}
	return func() int { mu.Lock(); defer mu.Unlock(); return len(kept) }
}

// With outside storage (as the owner's server has): a file goes straight
// there, sealed; who sees its folder gets its key and a link, nobody else;
// taken out, it's gone from there too.
func TestShelfOutside(t *testing.T) {
	s, owner, _ := chatStore(t)
	has := memStorage(t, s)
	h := newHub(s)
	srv := httptest.NewServer(routes(s, h))
	defer srv.Close()
	withFiles(t, s, owner, 1)
	join := func(name string) string {
		_, p := post(t, srv.URL+"/api/join", "", map[string]any{"name": name})
		return p["token"].(string)
	}
	a, b := join("Adds"), join("Looks")
	get := func(tok, path string) (int, map[string]any) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	plain := []byte("the plan, sealed before it leaves")
	code, slot := post(t, srv.URL+"/api/files/new", a, map[string]any{"name": "plan.txt", "type": "text/plain", "size": len(plain)})
	if code != 200 {
		t.Fatalf("a place: %d %v", code, slot)
	}
	f := slot["file"].(map[string]any)
	id, key := f["id"].(string), f["key"].(string)
	sealed, _ := efileSeal(key, plain)
	req, _ := newPut(slot["url"].(string), sealed)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("sending it: %v %v", res, err)
	}
	if code, out := post(t, srv.URL+"/api/files/"+id+"/done", a, nil); code != 200 {
		t.Fatalf("done: %d %v", code, out)
	}
	_, dir := post(t, srv.URL+"/api/shelf/1", a, map[string]any{"op": "folder", "name": "Plans"})
	folder := int64(dir["id"].(float64))
	if code, out := post(t, srv.URL+"/api/shelf/1", a, map[string]any{"op": "add", "folder": folder, "files": []string{id}}); code != 200 {
		t.Fatalf("add: %d %v", code, out)
	}
	list := func(tok string) (int, map[string]any) {
		return get(tok, "/api/shelf/1?folder="+strconv.FormatInt(folder, 10))
	}
	_, l := list(b)
	if l["items"].([]any)[0].(map[string]any)["file"].(map[string]any)["key"] != key {
		t.Fatalf("no key to open it with: %v", l)
	}
	code, link := get(b, "/api/files/"+id+"/link")
	if code != 200 {
		t.Fatalf("link: %d %v", code, link)
	}
	res, err := http.Get(link["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if got, err := efileOpen(key, body); err != nil || string(got) != string(plain) {
		t.Fatalf("what came back: %q %v", got, err)
	}
	// Only for a role: neither the list, nor a link to a file seen before.
	role, _ := s.SaveRole(owner, Role{Name: "Crew"})
	if _, err := s.shelfPerms(owner, 1, folder, []int64{role.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if code, _ := list(b); code != 400 {
		t.Fatal("someone it isn't for lists it")
	}
	if code, _ := get(b, "/api/files/"+id+"/link"); code != 404 {
		t.Fatal("someone it isn't for gets a link")
	}
	if _, err := s.shelfRemove(owner, 1, folder); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); has() > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("taken out, but still in the storage")
		}
	}
}

// What the first Matrix found (audits/2026-12-28-matrix-files.md).
func TestShelfRoleGone(t *testing.T) {
	s, owner, m := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	withFiles(t, s, owner, 1)
	role := func(name string, who Member) int64 {
		r, err := s.SaveRole(owner, Role{Name: name, Perms: PermSend})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetMemberRoles(owner, who.ID, []int64{r.ID}); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	old := role("Old", m)
	f, _ := s.shelfFolder(owner, 1, 0, "Private")
	if _, err := s.shelfPerms(owner, 1, f, []int64{old}, []int64{old}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoomPerms(owner, 1, []RoomPerm{{Role: old, Allow: PermManageMessages}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRole(owner, old); err != nil {
		t.Fatal(err)
	}
	if n := role("New", third); n == old {
		t.Fatalf("the new role got the deleted one's number, %d", n)
	}
	third, _ = s.ByID(third.ID)
	if s.canIn(third, 1, PermManageMessages) || len(s.RoomPerms(1)) != 0 {
		t.Fatal("a deleted role still counts in a room")
	}
	if a, b, c := names(t, s, third, 1, 0), names(t, s, m, 1, 0), names(t, s, owner, 1, 0); a != "" || b != "" || c != "Private/" {
		t.Fatalf("a folder whose role is gone: new role %q, who had it %q, owner %q", a, b, c)
	}
	// Whoever manages files says anew whom it's for: here, everyone.
	if _, err := s.shelfPerms(owner, 1, f, nil, nil); err != nil || names(t, s, m, 1, 0) != "Private/" {
		t.Fatalf("opened again: %v, %q", err, names(t, s, m, 1, 0))
	}
	// One deleted before roles were tidied up: put right at the start.
	s.db.Exec(`UPDATE shelf SET see = '[77]' WHERE id = ?; INSERT INTO room_perms (room_id, role_id, allow, deny) VALUES (1, 77, 1, 0)`, f)
	if err := s.tidyRoles(); err != nil {
		t.Fatal(err)
	}
	if it, _ := s.shelfItem(f); len(it.See) != 1 || it.See[0] != 0 || len(s.RoomPerms(1)) != 0 {
		t.Fatalf("left by an old deletion: %v, %v", it.See, s.RoomPerms(1))
	}
}

func TestShelfFull(t *testing.T) {
	s, owner, m := chatStore(t)
	withFiles(t, s, owner, 1)
	const mb = 1 << 20
	s.UpdateSettings(func(st *Settings) error { st.MaxStorageGB = 1; return nil })
	big := upFile(t, s, owner, "big", 1)
	s.db.Exec(`UPDATE files SET size = ? WHERE id = ?`, 1<<30, big)
	if err := s.shelfAdd(owner, 1, 0, []string{big}, false); err != nil {
		t.Fatal(err)
	}
	// Files fill it: one sent in the chat is refused, not taken and lost.
	var no noRoom
	if _, err := s.AddFile(m, "a", "", strings.NewReader("x"), 100*mb); !errors.As(err, &no) {
		t.Fatalf("a chat file with no room left: %v", err)
	}
	if l, _ := os.ReadDir(filepath.Join(s.dir, "files")); len(l) != 1 {
		t.Fatalf("the refused file stayed on the disk: %d files", len(l))
	}
	// A big upload on a slow line isn't thrown away under way; an old one is.
	now := time.Now()
	wait := func(id string, size int64, ago time.Duration) bool {
		s.db.Exec(`INSERT INTO files (id, member_id, name, type, size, at, stored, fkey) VALUES (?, ?, 'x', 'x', ?, ?, 'wait', '')`, id, m.ID, size, now.Add(-ago).Unix())
		s.UpdateSettings(func(st *Settings) error { st.MaxStorageGB = 5; return nil })
		if _, err := s.Cleanup(now); err != nil {
			t.Fatal(err)
		}
		var n int
		s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE id = ?`, id).Scan(&n)
		return n == 1
	}
	if !wait("slow", 250*mb, 2*time.Hour) || wait("small", mb, 2*time.Hour) || wait("left", 250*mb, 5*time.Hour) {
		t.Fatal("uploads under way: the wrong ones went")
	}
}

func TestRoomWithFilesDeleted(t *testing.T) {
	s, owner, m := chatStore(t)
	withFiles(t, s, owner, 1)
	id, _ := s.CreateRoom(m, RoomSettings{Name: "den", Private: "list"})
	s.db.Exec(`UPDATE rooms SET temporary = 0 WHERE id = ?`, id) // (as whoever manages rooms may choose)
	if err := s.setRoomFiles(m, id, true); err != nil {
		t.Fatal(err)
	}
	f, _ := s.shelfFolder(m, id, 0, "Maps")
	for _, n := range []string{"a", "b"} {
		if err := s.shelfAdd(m, id, f, []string{upFile(t, s, m, n, 1024)}, false); err != nil {
			t.Fatal(err)
		}
	}
	s.UpdateSettings(func(st *Settings) error { return setModules(st, nil) }) // (also with the module off)
	in, err := s.keptIn(m, id)
	if err != nil || in["count"] != 2 || in["bytes"] != int64(2048) || len(in["entries"].([]keptEntry)) != 3 {
		t.Fatalf("shown to who's in it: %v, %v", in, err)
	}
	out, err := s.keptIn(owner, id)
	if _, names := out["entries"]; err != nil || out["count"] != 2 || names {
		t.Fatalf("shown to an owner who isn't in it: %v, %v", out, err)
	}
	third, _, _ := s.Join("Third", "", "")
	if _, err := s.keptIn(third, id); err == nil {
		t.Fatal("shown to somebody who can't delete it")
	}
	if s.DeleteRoom(id, 0) == nil || s.DeleteRoom(id, 1) == nil {
		t.Fatal("deleted without having shown all that goes")
	}
	if err := s.DeleteRoom(id, 2); err != nil {
		t.Fatal(err)
	}
	var left int
	s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM shelf) + (SELECT COUNT(*) FROM files)`).Scan(&left)
	if l, _ := os.ReadDir(filepath.Join(s.dir, "files")); left != 0 || len(l) != 0 {
		t.Fatalf("left behind: %d entries, %d files on the disk", left, len(l))
	}
}
