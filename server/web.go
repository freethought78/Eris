package main

// Browsers (the web client, DESIGN.md 16.35). The web client itself lives on
// Cloudflare Pages (app.erischat.net), never here: this server serves no
// files for it. With -web NAME it only answers the same API a desktop member
// uses, on port 443 (-web-addr) for that name, with a certificate a browser
// trusts: from Let's Encrypt, got and renewed by itself (the TLS-ALPN
// challenge on that same port; kept in the data folder's acme/). Requests
// come from the web client's address (-web-app), so it's allowed to ask
// (CORS). Desktop apps keep using the usual port and its pinned
// certificate; nothing changes for them. A server answering browsers on
// another port (the test server beside the real one, which holds 443:
// DESIGN.md 16.37) gets its certificate through port 80 instead.

import (
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

// webHandler: the API, for the web client's own addresses (origins).
func webHandler(api http.Handler, origins []string) http.Handler {
	ok := map[string]bool{}
	for _, o := range origins {
		if o = strings.TrimSpace(o); o != "" {
			ok[strings.TrimSuffix(o, "/")] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Strict-Transport-Security", "max-age=31536000")
		h.Set("X-Content-Type-Options", "nosniff")
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "Eris's API only: the web client is at its own address", http.StatusNotFound)
			return
		}
		if o := r.Header.Get("Origin"); ok[o] {
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "86400")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		api.ServeHTTP(w, r)
	})
}

// startWeb answers browsers for name on addr, or says why it can't.
func startWeb(name, addr, dataDir string, origins []string, api http.Handler) *http.Server {
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS, // Let's Encrypt's terms, accepted by the owner who turns -web on
		HostPolicy: autocert.HostWhitelist(name),
		Cache:      autocert.DirCache(filepath.Join(dataDir, "acme")),
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("web: can't listen on %s: %v (no browsers)", addr, err)
		return nil
	}
	if _, port, _ := net.SplitHostPort(addr); port != "443" {
		go func() {
			ch := &http.Server{Addr: ":80", Handler: m.HTTPHandler(nil), ReadHeaderTimeout: 10 * time.Second}
			if err := ch.ListenAndServe(); err != nil {
				log.Printf("web: can't answer Let's Encrypt on port 80: %v (no certificate for %s unless it's already got one)", err, name)
			}
		}()
	}
	srv := &http.Server{Handler: webHandler(api, origins), TLSConfig: m.TLSConfig(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.ServeTLS(ln, "", ""); err != nil && err != http.ErrServerClosed {
			log.Printf("web: %v", err)
		}
	}()
	log.Printf("web: browsers reach this server as %s (for %s)", name, strings.Join(origins, ", "))
	return srv
}
