package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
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

// What 0.9.0's chat needs from internet servers passes the relay: search,
// pinned messages, banners and game packs (they were blocked).
func TestRemoteRelaysChatExtras(t *testing.T) {
	for _, c := range []struct{ method, route, want string }{
		{"GET", "/api/search", "api"},
		{"GET", "/api/rooms/3/pins", "api"},
		{"POST", "/api/banner", "api"},
		{"GET", "/api/banner/7", "media"},
		{"GET", "/api/packs", "api"},
		{"POST", "/api/packs", "api"},
		{"GET", "/api/packs/abc", "api"},
		{"DELETE", "/api/packs/abc", "api"},
		{"GET", "/api/packpics/0123abcd", "media"},
		{"POST", "/api/rooms/3/table/pack", "api"},
		{"GET", "/api/preview", ""}, // previews: each client fetches its own
		{"POST", "/api/rooms/3/pins", ""},
		{"GET", "/api/admin/status", ""},
	} {
		if k := remoteRequestKind(c.method, c.route); k != c.want {
			t.Errorf("%s %s through the relay: %q, want %q", c.method, c.route, k, c.want)
		}
	}
}

// Search and the pinned list from an internet server, through the browser
// client's relay, as the page asks for them (with the search words).
func TestBrowserRemoteSearchAndPins(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewTLSServer(routes(store, newHub(store)))
	defer upstream.Close()
	body, _ := json.Marshal(map[string]any{"name": "Billy", "owner_code": store.Settings().OwnerCode})
	resp, err := upstream.Client().Post(upstream.URL+"/api/join", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var joined map[string]any
	json.NewDecoder(resp.Body).Decode(&joined)
	resp.Body.Close()
	token, _ := joined["token"].(string)
	if resp.StatusCode != 200 || token == "" {
		t.Fatalf("join: %d %v", resp.StatusCode, joined)
	}
	m, _ := store.ByToken(token)
	rooms, _ := store.Rooms(m)
	msg, err := store.AddMessage(m, rooms[0].ID, "the left ear only", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pin(m, msg.ID, true); err != nil {
		t.Fatal(err)
	}

	const host = "friend.example"
	const address = host + ":7300"
	pin := sha256.Sum256(upstream.Certificate().Raw)
	gateway := &browserRemote{}
	gateway.transport(address, host, pin).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
	}
	get := func(route string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17300/remote/"+address+"/"+base64.RawURLEncoding.EncodeToString(pin[:])+route, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		gateway.ServeHTTP(res, req)
		return res.Code, res.Body.String()
	}
	if code, body := get("/api/search?q=" + url.QueryEscape("left ear")); code != 200 || !strings.Contains(body, "the left ear only") {
		t.Fatalf("search through the relay: %d %s", code, body)
	}
	if code, body := get("/api/search?q=nothing-like-it"); code != 200 || strings.Contains(body, "left ear") {
		t.Fatalf("the search words didn't reach the server: %d %s", code, body)
	}
	if code, body := get(fmt.Sprintf("/api/rooms/%d/pins", rooms[0].ID)); code != 200 || !strings.Contains(body, "the left ear only") {
		t.Fatalf("pins through the relay: %d %s", code, body)
	}
}
