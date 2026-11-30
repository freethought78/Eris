package main

import (
	"net/http/httptest"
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
