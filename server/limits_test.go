package main

import (
	"net/http/httptest"
	"testing"
)

// The machine's ceilings (-limits, DESIGN.md 16.5): the owner's settings
// can't go above them, from the app or by editing settings.json.
func TestLimitsAreCeilings(t *testing.T) {
	limits = Limits{MaxStorageGB: 25, MaxFileMB: 250}
	defer func() { limits = Limits{} }()
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub := newHub(store)
	mux := routes(store, hub)
	adminRoutes(mux, store, hub, &control{})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	_, me := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Alex", "owner_code": store.Settings().OwnerCode})
	tok := me["token"].(string)

	if st, out := post(t, srv.URL+"/api/admin/settings", tok, map[string]any{"max_storage_gb": 30}); st != 400 {
		t.Fatalf("30 GB over a 25 GB ceiling: %d %v", st, out)
	}
	if st, out := post(t, srv.URL+"/api/admin/settings", tok, map[string]any{"max_file_mb": 251}); st != 400 {
		t.Fatalf("251 MB over a 250 MB ceiling: %d %v", st, out)
	}
	st, out := post(t, srv.URL+"/api/admin/settings", tok, map[string]any{"max_storage_gb": 25, "max_file_mb": 100, "file_retention_days": 30, "message_retention_days": 30})
	if st != 200 || out["storage"].(map[string]any)["max_storage_gb"].(float64) != 25 {
		t.Fatalf("within the ceilings: %d %v", st, out)
	}
	// settings.json edited by hand above the ceiling: still held to it.
	store.UpdateSettings(func(s *Settings) error { s.MaxStorageGB, s.MaxFileMB = 500, 0; return nil })
	if got := store.Settings().maxStorage() >> 30; got != 25 {
		t.Fatalf("storage %d GB, ceiling 25", got)
	}
	if got := store.Settings().maxFile() >> 20; got != 100 {
		t.Fatalf("an unset file size: %d MB (the default, under the ceiling)", got)
	}
	// Not the owner: no.
	_, other := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Friend"})
	if st, _ := post(t, srv.URL+"/api/admin/settings", other["token"].(string), map[string]any{"max_storage_gb": 1}); st != 403 {
		t.Fatalf("a member changed the settings: %d", st)
	}
}
