package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowserHandler(t *testing.T) {
	const host = "127.0.0.1:17300"
	const origin = "http://" + host
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("Eris"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "index-testHash.js"), []byte("export {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := browserHandler(dir, host, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		name, method, path, host, origin, site, upgrade string
		status                                          int
	}{
		{"page", "GET", "/", host, "", "cross-site", "", 200},
		{"asset", "GET", "/assets/index-testHash.js", host, "", "", "", 200},
		{"missing asset", "GET", "/assets/missing.js", host, "", "", "", 404},
		{"join", "POST", "/api/join", host, origin, "same-origin", "", 204},
		{"join missing origin", "POST", "/api/join", host, "", "", "", 403},
		{"localhost rebinding", "GET", "/", "other.test:17300", "", "", "", 403},
		{"external join", "POST", "/api/join", host, "https://other.test", "cross-site", "", 403},
		{"same site other origin", "GET", "/api/files/one", host, "", "same-site", "", 403},
		{"socket", "GET", "/api/ws", host, origin, "same-origin", "websocket", 204},
		{"socket missing origin", "GET", "/api/ws", host, "", "", "websocket", 403},
		{"external voice socket", "GET", "/rtc", host, "https://other.test", "cross-site", "websocket", 403},
		{"container control", "POST", "/api/admin/stop", host, origin, "same-origin", "", 404},
		{"static listing", "GET", "/assets/", host, "", "", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, origin+tc.path, nil)
			req.Host = tc.host
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.site)
			req.Header.Set("Upgrade", tc.upgrade)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("got %d, want %d", res.Code, tc.status)
			}
			if tc.path == "/" && tc.status == 200 && res.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("page is missing its Content-Security-Policy")
			}
			if tc.status == 200 || tc.status == 204 || tc.name == "missing asset" {
				wantCache := "no-store"
				if tc.name == "asset" {
					wantCache = "private, max-age=31536000, immutable"
				}
				if got := res.Header().Get("Cache-Control"); got != wantCache {
					t.Fatalf("Cache-Control = %q, want %q", got, wantCache)
				}
			}
		})
	}
}
