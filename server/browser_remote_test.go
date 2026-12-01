package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBrowserRemoteChecksCertificateAndFiltersResponse(t *testing.T) {
	var requests atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer example" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected headers at the remote server")
		}
		w.Header().Set("Link", "</untrusted.js>; rel=preload; as=script")
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Set-Cookie", "remote=bad")
		w.Header().Set("Clear-Site-Data", `"*"`)
		if r.URL.Path == "/api/files/example" {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Disposition", `inline; filename="example.html"`)
			w.Write([]byte("<script>remote content</script>"))
			return
		}
		http.Redirect(w, r, "https://other.example/", http.StatusTemporaryRedirect)
	}))
	defer upstream.Close()

	const host = "friend.example"
	const address = host + ":7300"
	const origin = "http://127.0.0.1:17300"
	pin := sha256.Sum256(upstream.Certificate().Raw)
	wrongPin := sha256.Sum256([]byte("wrong pin"))
	gateway := &browserRemote{}
	for _, expected := range [][sha256.Size]byte{pin, wrongPin} {
		// Substitute a loopback listener for the dialer only in this test.
		gateway.transport(address, host, expected).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
		}
	}
	request := func(route string, expected [sha256.Size]byte) *httptest.ResponseRecorder {
		url := origin + "/remote/" + address + "/" + base64.RawURLEncoding.EncodeToString(expected[:]) + route
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("Authorization", "Bearer example")
		req.Header.Set("Cookie", "local=private")
		res := httptest.NewRecorder()
		gateway.ServeHTTP(res, req)
		return res
	}

	res := request("/api/files/example", pin)
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(res.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("unexpected download response: %d, %v", res.Code, res.Header())
	}
	for _, header := range []string{"Set-Cookie", "Clear-Site-Data", "Link"} {
		if res.Header().Get(header) != "" {
			t.Errorf("remote header escaped the filter: %s", header)
		}
	}
	if res := request("/api/info", wrongPin); res.Code != http.StatusBadGateway || !strings.Contains(res.Body.String(), "certificate does not match") {
		t.Errorf("expected a certificate mismatch, got %d %s", res.Code, res.Body.String())
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("the mismatched connection reached HTTP: %d requests", got)
	}
	if res := request("/api/info", pin); res.Code != http.StatusBadGateway || res.Header().Get("Location") != "" {
		t.Errorf("remote redirect was allowed: %d %v", res.Code, res.Header())
	}
}

func TestBrowserRemotePublicAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "100.64.1.2", "169.254.169.254", "192.168.1.1",
		"::1", "fc00::1", "fe80::1", "::ffff:127.0.0.1", "64:ff9b::a00:1", "2001:db8::1"} {
		if publicRemoteIP(netip.MustParseAddr(address)) {
			t.Errorf("allowed non-public address %s", address)
		}
	}
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !publicRemoteIP(netip.MustParseAddr(address)) {
			t.Errorf("rejected public address %s", address)
		}
	}
}

// The browser client's diagnostics reach internet servers through the relay
// (Dev Notes #159 needed the sender's side and had none).
func TestRemoteRelaysDiagnostics(t *testing.T) {
	if k := remoteRequestKind("POST", "/api/diag"); k != "api" {
		t.Fatalf("POST /api/diag through the relay: %q, want api", k)
	}
	if k := remoteRequestKind("GET", "/api/admin/diag"); k != "" {
		t.Fatalf("GET /api/admin/diag must stay blocked, got %q", k)
	}
}
