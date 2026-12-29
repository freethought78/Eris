package main

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// What the Matrix of 2026-12-29 found in rooms (audits/2026-12-29-matrix-rooms.md).

// A room's number is never used again, nor what hung on it.
func TestRoomNumbers(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, _ := s.Join("Owner", "", s.Settings().OwnerCode)
	other, _, _ := s.Join("Other", "", "")
	roles, _ := s.Roles()
	a, _ := s.CreateRoom(owner, RoomSettings{Name: "a"})
	if err := s.SetRoomPerms(owner, a, []RoomPerm{{Role: roles[0].ID, Deny: PermView}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRoom(a, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := s.CreateRoom(owner, RoomSettings{Name: "b", Private: "list"})
	if b != a+1 || len(s.RoomPerms(a))+len(s.RoomPerms(b)) != 0 {
		t.Fatal("the number of a room that's gone, or its permissions, used again: ", a, b)
	}
	s.DeleteRoom(b, 0)
	if dm, _ := s.OpenDM(owner, other.ID); dm != b+1 {
		t.Fatal("a direct message got a used number: ", dm)
	}
	// A server from before: it doesn't know which it has used.
	s.DeleteRoom(b+1, 0)
	s.UpdateSettings(func(st *Settings) error { st.LastRoom = 0; return nil })
	s.db.Exec(`INSERT INTO room_perms (room_id, role_id, allow, deny) VALUES (7, 1, 0, 1)`)
	s.Close()
	if s, _, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if len(s.RoomPerms(7)) != 0 {
		t.Fatal("what names a room that's gone stayed")
	}
	if c, _ := s.CreateRoom(owner, RoomSettings{Name: "c"}); c < 1000 {
		t.Fatal("an older server goes on with numbers it may have used: ", c)
	}
}

// Who keeps a private room, who sees it, and that the server always has one
// open to everybody; settings are saved whole.
func TestRoomKeepers(t *testing.T) {
	s, owner, maker := chatStore(t)
	mgr, _, _ := s.Join("Manager", "", "")
	third, _, _ := s.Join("Third", "", "")
	r, _ := s.SaveRole(owner, Role{Name: "Rooms", Perms: PermManageRooms})
	s.SetMemberRoles(owner, mgr.ID, []int64{r.ID})
	mgr, _ = s.ByID(mgr.ID)
	inner, _ := s.CreateRoom(maker, RoomSettings{Name: "inner", Private: "list", Allowed: []int64{third.ID}})
	listed := func(m Member, id int64) bool {
		rooms, _ := s.Rooms(m)
		for _, x := range rooms {
			if x.ID == id {
				return true
			}
		}
		return false
	}
	if listed(mgr, inner) || s.canChangeRoom(mgr, inner) {
		t.Fatal("somebody who manages rooms sees, or deletes, a private room they aren't in")
	}
	if !listed(owner, inner) || !s.canChangeRoom(owner, inner) || s.CanAccess(owner, inner) {
		t.Fatal("an administrator sees that it's there and can delete it, not go in")
	}
	if !s.keepsRoom(maker, inner) || s.keepsRoom(owner, inner) || !s.keepsRoom(owner, 1) || s.keepsRoom(mgr, 1) {
		t.Fatal("who says who's in")
	}

	// The last open room stays open.
	if s.DeleteRoom(1, 0) == nil || s.UpdateRoom(1, RoomSettings{Name: "Lobby", Private: "list"}) == nil {
		t.Fatal("no room left that newcomers can see")
	}
	two, _ := s.CreateRoom(maker, RoomSettings{Name: "two"})
	if err := s.UpdateRoom(1, RoomSettings{Name: "Lobby", Private: "list"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateRoom(1, RoomSettings{Name: "Lobby"}); err != nil {
		t.Fatal(err)
	}

	// Whole or not at all.
	topic := "new"
	s.db.Exec(`UPDATE rooms SET has_files = 1 WHERE id = ?`, two)
	if s.UpdateRoom(two, RoomSettings{Name: "x", Temporary: true, Topic: &topic}) == nil {
		t.Fatal("a room that keeps files disappears")
	}
	var now string
	s.db.QueryRow(`SELECT name || topic FROM rooms WHERE id = ?`, two).Scan(&now)
	if now != "two" {
		t.Fatal("half of it was saved: ", now)
	}

	// The maker goes: their open room is nobody's in particular, the private
	// one goes to who runs it by its record (whose app says so), and only then.
	s.db.Exec(`INSERT INTO vault_log (space, seq, body, sig) VALUES (?, 1, '{}', '')`, "r"+strconv.FormatInt(inner, 10))
	if s.ClaimRoom(third, inner) == nil {
		t.Fatal("claimed while its maker is here")
	}
	if _, err := s.Remove(owner, maker.ID, false); err != nil {
		t.Fatal(err)
	}
	if s.RoomOwner(two) != 0 || s.RoomOwner(inner) != maker.ID {
		t.Fatal("whose rooms: ", s.RoomOwner(two), s.RoomOwner(inner))
	}
	if s.ClaimRoom(mgr, inner) == nil {
		t.Fatal("claimed by somebody who isn't in it")
	}
	if err := s.ClaimRoom(third, inner); err != nil || !s.keepsRoom(third, inner) || !s.canChangeRoom(third, inner) {
		t.Fatal("nobody runs it now: ", err)
	}
}

// Who's taken out of a private room is out of its call, as is everybody when
// a room is deleted; who comes in hears who's in the call already; and who
// may not speak doesn't hold up a line.
func TestRoomsAndTheirCalls(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := newHub(store)
	srv := httptest.NewServer(routes(store, h))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Player"})
	owner, _ := store.ByToken(host["token"].(string))
	player, _ := store.ByToken(pl["token"].(string))
	a := dial(t, srv, host["token"].(string))
	a.next("hello")
	b := dial(t, srv, pl["token"].(string))
	b.next("hello")
	out := func(what string, room int64) {
		t.Helper()
		if v := b.next("voice-out"); v["room_id"] != float64(room) || v["why"] == "" {
			t.Fatal(what, v)
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.voice[player.ID] != 0 {
			t.Fatal(what, ": still in the call")
		}
	}
	list, _ := store.CreateRoom(owner, RoomSettings{Name: "list", Private: "list", Allowed: []int64{player.ID}})
	h.setVoice(player, list)
	a.send(map[string]any{"type": "room-update", "id": list, "room": map[string]any{"name": "list", "private": "list", "allowed": []int64{}}})
	out("taken off the list", list)
	pw, _ := store.CreateRoom(owner, RoomSettings{Name: "pw", Private: "password", Password: "x"})
	store.Unlock(player, pw, "x")
	h.setVoice(player, pw)
	a.send(map[string]any{"type": "room-update", "id": pw, "room": map[string]any{"name": "pw", "private": "password", "password": "y"}})
	out("another password", pw)

	h.setVoice(owner, pw)
	b.send(map[string]any{"type": "room-calls", "id": pw})
	b.send(map[string]any{"type": "room-unlock", "id": pw, "password": "y"})
	b.send(map[string]any{"type": "room-calls", "id": pw})
	if v := b.next("voice"); v["member_id"] != float64(owner.ID) || v["room_id"] != float64(pw) {
		t.Fatal("who's in the call: ", v)
	}
	b.next("queue")

	open, _ := store.CreateRoom(owner, RoomSettings{Name: "open"})
	h.setVoice(player, open)
	a.send(map[string]any{"type": "room-delete", "id": open})
	out("its room was deleted", open)

	// Somebody else's private room: what it's called can change, not who's in it.
	r, _ := store.SaveRole(owner, Role{Name: "Rooms", Perms: PermManageRooms})
	store.SetMemberRoles(owner, player.ID, []int64{r.ID})
	a.send(map[string]any{"type": "ping"})
	b2 := dial(t, srv, pl["token"].(string)) // (with the role)
	b2.next("hello")
	b2.send(map[string]any{"type": "room-update", "id": pw, "room": map[string]any{"name": "ours", "private": ""}})
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var name, private string
		store.db.QueryRow(`SELECT name, private FROM rooms WHERE id = ?`, pw).Scan(&name, &private)
		if name == "ours" {
			if private != "password" || !store.CanAccess(player, pw) {
				t.Fatal("opened by somebody who doesn't keep it")
			}
			break
		}
		if time.Now().After(end) {
			t.Fatal("not even its name")
		}
	}

	q, _ := store.CreateRoom(owner, RoomSettings{Name: "q", MicQueue: true})
	h.setVoice(player, q)
	c := &client{mem: player, send: make(chan []byte, 50)}
	if err := h.queueMsg(c, inMsg{Type: "queue-raise", RoomID: q}); err != nil {
		t.Fatal(err)
	}
	roles, _ := store.Roles()
	store.SetRoomPerms(owner, q, []RoomPerm{{Role: roles[0].ID, Deny: PermSpeak}})
	h.refreshCalls()
	if len(h.queueOf(q)) != 0 || h.queueMsg(c, inMsg{Type: "queue-raise", RoomID: q}) == nil {
		t.Fatal("somebody who may not speak is in the line")
	}
}
