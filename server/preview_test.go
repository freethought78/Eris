package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicIP(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.9", "169.254.1.1", "100.64.3.4", "::1", "fe80::1", "fd00::1", "0.0.0.0"} {
		if publicIP(net.ParseIP(a)) {
			t.Errorf("%s counted as public", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111"} {
		if !publicIP(net.ParseIP(a)) {
			t.Errorf("%s counted as not public", a)
		}
	}
}

func TestPreview(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n0000")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pic.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case "/plain":
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte("hi"))
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<html><head><title>Fallback</title>
<meta property="og:title" content="A &amp; B">
<meta content="About things" name='description'>
<meta property="og:image" content="/pic.png"></head><body>x</body></html>`))
		}
	}))
	defer srv.Close()

	pv := newPreviews()
	if _, ok := pv.get(context.Background(), srv.URL+"/page"); ok {
		t.Fatal("a page on this PC was previewed")
	}
	previewLocalOK = true
	defer func() { previewLocalOK = false }()
	pv = newPreviews()
	p, ok := pv.get(context.Background(), srv.URL+"/page")
	if !ok || p.Title != "A & B" || p.Description != "About things" || !strings.HasPrefix(p.Image, "/api/preview/img/") {
		t.Fatalf("preview: %+v %v", p, ok)
	}
	if im := pv.images[strings.TrimPrefix(p.Image, "/api/preview/img/")]; im == nil || string(im.body) != string(png) {
		t.Fatal("the picture wasn't kept")
	}
	if _, ok := pv.get(context.Background(), srv.URL+"/plain"); ok {
		t.Fatal("a text file got a preview")
	}
	if _, ok := pv.get(context.Background(), "file:///etc/passwd"); ok {
		t.Fatal("a file link got a preview")
	}
}

// A host never fetches previews for its members (each app reads its own):
// a normal server has no /api/preview.
func TestHostServesNoPreviews(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	for _, path := range []string{"/api/preview?u=https://example.com/", "/api/preview/img/0123"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s on a host: %d, want 404", path, resp.StatusCode)
		}
	}
}
