package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.2.0", "0.1.9", true}, {"0.1.10", "0.1.9", true}, {"0.1.0", "0.1.0-dev", true},
		{"0.1.0-dev", "0.1.0", false}, {"0.1.0", "0.1.0", false},
		{"0.20.0-rc.2", "0.20.0-rc.1", true}, {"0.20.0-rc.1", "0.20.0-rc.2", false}, {"0.20.0", "0.20.0-rc.2", true},
		{"0.20.0-rc.1", "0.19.1", true}, {"0.20.0-rc.1", "0.20.0-dev", false}, {"v1.0.0", "0.9.9", true}, {"0.1.0", "0.2.0", false}} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// A fake GitHub with one release: the update must replace the program, and
// refuse a download that doesn't match SHA256SUMS.
func TestSelfUpdate(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho new server\n")
	sum := sha256.Sum256(newBin)
	sums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName())
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","assets":[{"name":%q,"browser_download_url":"%s/bin"},{"name":"SHA256SUMS","browser_download_url":"%s/sums"}]}`,
				assetName(), srv.URL, srv.URL)
		case "/bin":
			w.Write(newBin)
		case "/sums":
			fmt.Fprint(w, sums)
		}
	}))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "eris-server")
	os.WriteFile(exe, []byte("old"), 0o755)
	v, err := selfUpdate(context.Background(), srv.URL+"/latest", exe)
	if err != nil || v != "9.9.9" {
		t.Fatalf("update: %q %v", v, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(newBin) {
		t.Fatalf("program not replaced: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Fatalf("old program not kept: %q", b)
	}

	sums = fmt.Sprintf("%s  %s\n", hex.EncodeToString(make([]byte, 32)), assetName()) // wrong checksum
	os.WriteFile(exe, []byte("old"), 0o755)
	if _, err := selfUpdate(context.Background(), srv.URL+"/latest", exe); err == nil {
		t.Fatal("a download with the wrong checksum was accepted")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatalf("program changed after a failed update: %q", b)
	}

	// A release with a compressed copy too: that's the one fetched, unpacked
	// and checked against the program's own checksum (DESIGN.md 16.38).
	sums = fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName())
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(newBin)
	zw.Close()
	asked := map[string]bool{}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path] = true
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","assets":[{"name":%[1]q,"browser_download_url":"%[3]s/bin"},{"name":%[2]q,"browser_download_url":"%[3]s/bin.gz"},{"name":"SHA256SUMS","browser_download_url":"%[3]s/sums"}]}`,
				assetName(), assetName()+".gz", "http://"+r.Host)
		case "/bin.gz":
			w.Write(gz.Bytes())
		case "/sums":
			fmt.Fprint(w, sums)
		}
	}))
	defer srv2.Close()
	os.WriteFile(exe, []byte("old"), 0o755)
	if v, err := selfUpdate(context.Background(), srv2.URL+"/latest", exe); err != nil || v != "9.9.9" {
		t.Fatalf("compressed update: %q %v", v, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(newBin) || !asked["/bin.gz"] || asked["/bin"] {
		t.Fatalf("the compressed copy wasn't the one used: %q %v", b, asked)
	}
}
