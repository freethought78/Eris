package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Diagnostics: any member's app sends them; they are kept in a file of theirs for the day.
func TestDiagnostics(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, _, _ = s.Join("Owner", "", s.Settings().OwnerCode)
	m, memberTok, _ := s.Join("Danny", "", "")
	mux := http.NewServeMux()
	diagRoutes(mux, s)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	call := func(method, path, tok, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return resp.StatusCode, b.String()
	}
	if code, _ := call("POST", "/api/diag", memberTok, `[{"kind":"log","text":"hello"},{"kind":"voice","rtt_ms":31}]`); code != 200 {
		t.Fatalf("posting: %d", code)
	}
	if code, _ := call("POST", "/api/diag", "nobody", `[]`); code != http.StatusUnauthorized {
		t.Fatalf("a stranger posted: %d", code)
	}
	files, _ := filepath.Glob(filepath.Join(logDir(dir), diagPrefix(m)+"-*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("kept in: %v", files)
	}
	if b, _ := os.ReadFile(files[0]); strings.Count(strings.TrimSpace(string(b)), "\n") != 1 || !strings.Contains(string(b), `"rtt_ms":31`) {
		t.Fatalf("kept: %s", b)
	}
}
