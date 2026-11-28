package main

import (
	"os"
	"path/filepath"
	"testing"
)

// After an update, the version left is handed to the new server once: by
// the file restartSelf writes, or (from older servers) by the environment.
func TestUpdatedFrom(t *testing.T) {
	dir := t.TempDir()
	if v := updatedFrom(dir); v != "" {
		t.Fatalf("nothing written, got %q", v)
	}
	os.WriteFile(filepath.Join(dir, "updated-from"), []byte("0.3.2\n"), 0o600)
	if v := updatedFrom(dir); v != "0.3.2" {
		t.Fatalf("got %q, want 0.3.2", v)
	}
	if v := updatedFrom(dir); v != "" {
		t.Fatalf("read twice: %q", v)
	}
	t.Setenv("ERIS_UPDATED_FROM", "0.3.1")
	if v := updatedFrom(dir); v != "0.3.1" {
		t.Fatalf("from the environment: got %q", v)
	}
	if os.Getenv("ERIS_UPDATED_FROM") != "" {
		t.Fatal("left in the environment")
	}
}

func TestWithoutEnv(t *testing.T) {
	got := withoutEnv([]string{"A=1", "ERIS_UPDATED_FROM=0.3.2", "ERIS_UPDATED_FROMX=1"}, "ERIS_UPDATED_FROM")
	if len(got) != 2 || got[0] != "A=1" || got[1] != "ERIS_UPDATED_FROMX=1" {
		t.Fatalf("got %v", got)
	}
}
