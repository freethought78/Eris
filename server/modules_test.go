package main

import (
	"net/http/httptest"
	"testing"
)

func withTable(t *testing.T, s *Store) {
	t.Helper()
	if err := s.UpdateSettings(func(st *Settings) error { return setModules(st, []string{"table"}) }); err != nil {
		t.Fatal(err)
	}
}

// Modules (DESIGN.md 16.53): a new server has none and shows nothing of
// them; the owner puts the table on; put off again, rooms lose it and keep
// what was on it.
func TestModules(t *testing.T) {
	dir := t.TempDir()
	store, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(store)
	srv := httptest.NewServer(routes(store, h))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	a := dial(t, srv, host["token"].(string))
	hello := a.next("hello")
	if on := hello["server"].(map[string]any)["modules"].([]any); len(on) != 0 {
		t.Fatalf("a new server has %v", on)
	}
	about := map[string]string{}
	for _, p := range hello["perm_list"].([]any) {
		about[p.(map[string]any)["key"].(string)], _ = p.(map[string]any)["module"].(string)
	}
	if about["tables"] != "table" || about["packs"] != "table" || about["send"] != "" {
		t.Fatalf("permissions and their modules: %v", about)
	}
	room := hello["rooms"].([]any)[0].(map[string]any)["id"].(float64)
	a.send(map[string]any{"type": "table-add", "room_id": room})
	a.next("error")
	has := func() bool { v, _ := a.next("rooms")["rooms"].([]any)[0].(map[string]any)["table"].(bool); return v }

	withTable(t, store)
	h.modulesChanged()
	if has() {
		t.Fatal("a room has a table nobody added")
	}
	a.send(map[string]any{"type": "table-add", "room_id": room})
	if !has() {
		t.Fatal("no table after adding one")
	}
	a.send(map[string]any{"type": "table-open", "room_id": room})
	a.next("table")
	a.send(map[string]any{"type": "table-op", "room_id": room, "data": map[string]any{"op": "setup", "pack": "chess"}})
	a.next("table-update")

	if err := store.UpdateSettings(func(st *Settings) error { return setModules(st, nil) }); err != nil {
		t.Fatal(err)
	}
	h.modulesChanged()
	a.next("table-removed")
	if has() {
		t.Fatal("the table shows with the module off")
	}
	withTable(t, store)
	h.modulesChanged()
	if !has() || len(h.tableAt(int64(room)).Objs) == 0 {
		t.Fatal("what was on the table is gone")
	}
	if store.UpdateSettings(func(st *Settings) error { return setModules(st, []string{"nonsense"}) }) == nil {
		t.Fatal("a module there isn't")
	}
	store.Close()

	// A server from before there was a choice keeps its table.
	if store, _, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateSettings(func(st *Settings) error { st.Modules = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	store.Close()
	if store, _, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if !store.hasModule("table") {
		t.Fatal("a server from before lost its table")
	}
}
