package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// This update's chat over the real connection: formatting goes through as
// text, a poll arrives with its poll, a vote and a pin come back.
func TestPollAndPinOverTheHub(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Player"})
	a := dial(t, srv, host["token"].(string))
	room := a.next("hello")["rooms"].([]any)[0].(map[string]any)["id"].(float64)
	b := dial(t, srv, pl["token"].(string))
	b.next("hello")

	b.send(map[string]any{"type": "message", "room_id": room, "text": "**bold**", "files": []string{}})
	if m := a.next("message"); m["message"].(map[string]any)["text"] != "**bold**" {
		t.Fatalf("message: %v", m)
	}
	b.send(map[string]any{"type": "message", "room_id": room, "text": "Tonight?", "files": []string{}, "poll": map[string]any{"question": "Tonight?", "options": []string{"Chess", "Go"}, "multi": false}})
	m := a.next("message")["message"].(map[string]any)
	if m["poll"] == nil {
		t.Fatalf("the poll didn't come: %v", m)
	}
	a.send(map[string]any{"type": "poll-vote", "id": m["id"], "option": 0, "on": true})
	if p := b.next("poll"); len(p["poll"].(map[string]any)["options"].([]any)[0].(map[string]any)["votes"].([]any)) != 1 {
		t.Fatalf("vote: %v", p)
	}
	a.send(map[string]any{"type": "pin", "id": m["id"], "on": true})
	if p := b.next("pin"); p["pinned"].(float64) == 0 {
		t.Fatalf("pin: %v", p)
	}
}

// A hidden poll: while it runs each member gets only their own choice and
// the turnout (over the hub and in the history); once it ends, everything.
func TestHiddenPoll(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Player"})
	a := dial(t, srv, host["token"].(string))
	room := a.next("hello")["rooms"].([]any)[0].(map[string]any)["id"].(float64)
	b := dial(t, srv, pl["token"].(string))
	b.next("hello")
	votes := func(p map[string]any, i int) int {
		return len(p["options"].([]any)[i].(map[string]any)["votes"].([]any))
	}
	a.send(map[string]any{"type": "message", "room_id": room, "text": "Who?", "files": []string{}, "poll": map[string]any{"question": "Who?", "options": []string{"Red", "Blue"}, "hidden": true}})
	id := b.next("message")["message"].(map[string]any)["id"]
	a.next("message")
	a.send(map[string]any{"type": "poll-vote", "id": id, "option": 0, "on": true})
	if p := b.next("poll")["poll"].(map[string]any); votes(p, 0) != 0 || p["voters"].(float64) != 1 {
		t.Fatalf("the other member saw a hidden poll's votes: %v", p)
	}
	if p := a.next("poll")["poll"].(map[string]any); votes(p, 0) != 1 {
		t.Fatalf("the voter didn't see their own choice: %v", p)
	}
	// The history: hidden too.
	req, _ := http.NewRequest("GET", srv.URL+"/api/rooms/"+itoa(int64(room))+"/messages", nil)
	req.Header.Set("Authorization", "Bearer "+pl["token"].(string))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var hist []map[string]any
	json.NewDecoder(resp.Body).Decode(&hist)
	resp.Body.Close()
	for _, m := range hist {
		if m["poll"] != nil && votes(m["poll"].(map[string]any), 0) != 0 {
			t.Fatalf("the history showed a hidden poll's votes: %v", m["poll"])
		}
	}
	a.send(map[string]any{"type": "poll-end", "id": id})
	if p := b.next("poll")["poll"].(map[string]any); votes(p, 0) != 1 {
		t.Fatalf("an ended hidden poll still hid its results: %v", p)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Someone who runs a room, but not rooms in general, changes theirs: a room
// that was made to last stays so, also with files in it, and a new one of
// theirs still vanishes (audits/2026-12-28-matrix-files.md, find 5). And a
// room that keeps files goes only with the number of them that was shown.
func TestOwnRoomOverTheHub(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Player"})
	owner, _ := store.ByToken(host["token"].(string))
	b := dial(t, srv, pl["token"].(string))
	b.next("hello")
	b.send(map[string]any{"type": "room-create", "room": map[string]any{"name": "den"}})
	id := int64(b.next("room-created")["id"].(float64))
	b.next("rooms")
	look := func() (name string, temporary bool) {
		store.db.QueryRow(`SELECT name, temporary FROM rooms WHERE id = ?`, id).Scan(&name, &temporary)
		return
	}
	if _, temp := look(); !temp {
		t.Fatal("a member's new room lasts")
	}
	store.db.Exec(`UPDATE rooms SET temporary = 0 WHERE id = ?`, id) // (as whoever manages rooms may choose)
	withFiles(t, store, owner, id)
	if err := store.shelfAdd(owner, id, 0, []string{upFile(t, store, owner, "map", 5)}, false); err != nil {
		t.Fatal(err)
	}
	b.send(map[string]any{"type": "room-update", "id": id, "room": map[string]any{"name": "lair", "temporary": true}})
	b.next("rooms")
	if name, temp := look(); name != "lair" || temp {
		t.Fatalf("after its owner renamed it: %q, vanishes: %v", name, temp)
	}
	b.send(map[string]any{"type": "room-delete", "id": id}) // (an older app: it doesn't know what goes)
	b.next("error")
	b.send(map[string]any{"type": "room-delete", "id": id, "kept": 1})
	b.next("rooms")
	if name, _ := look(); name != "" {
		t.Fatal("still there")
	}
}
