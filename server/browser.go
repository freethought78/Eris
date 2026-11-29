package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// browserHandler is used only by the loopback-published Compose server. In
// particular, the Host check prevents a DNS-rebinding site from reaching it.
func browserHandler(dir, host string, api http.Handler) http.Handler {
	origin := "http://" + host
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "Use "+origin, http.StatusForbidden)
			return
		}
		if from := r.Header.Get("Origin"); from != "" && from != origin {
			http.Error(w, "Cross-origin requests are forbidden", http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; "+
			"connect-src 'self' ws://"+host+"; img-src 'self' data: blob: https://i.ytimg.com; "+
			"frame-src https://www.youtube-nocookie.com; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; "+
			"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")

		path := r.URL.Path
		switch {
		case strings.HasPrefix(path, "/api/admin/"):
			http.NotFound(w, r)
		case strings.HasPrefix(path, "/api/"), path == "/rtc", strings.HasPrefix(path, "/rtc/"):
			site := r.Header.Get("Sec-Fetch-Site")
			needsOrigin := r.Method != http.MethodGet && r.Method != http.MethodHead ||
				strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
			if (site != "" && site != "same-origin" && site != "none") || (needsOrigin && r.Header.Get("Origin") != origin) {
				http.Error(w, "Cross-origin requests are forbidden", http.StatusForbidden)
				return
			}
			api.ServeHTTP(w, r)
		case (r.Method == http.MethodGet || r.Method == http.MethodHead) && path == "/":
			if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
				http.Error(w, "The browser build is starting. Refresh in a moment.", http.StatusServiceUnavailable)
				return
			}
			files.ServeHTTP(w, r)
		case (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			strings.HasPrefix(path, "/assets/") && !strings.Contains(strings.TrimPrefix(path, "/assets/"), "/") && path != "/assets/":
			files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}
