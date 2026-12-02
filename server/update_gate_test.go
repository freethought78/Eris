package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Everyone on the newest Eris (DESIGN.md 16.14): an app older than the
// server, or one that doesn't say its version, is turned away with 4004;
// the same version and bots get in.
func TestOlderAppsTurnedAway(t *testing.T) {
	old := version
	version = "0.12.0"
	defer func() { version = old }()
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()
	_, me := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Alex", "owner_code": store.Settings().OwnerCode})
	tok := me["token"].(string)

	try := func(auth map[string]any) (hello bool, code websocket.StatusCode, reason string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.CloseNow()
		c := &wsc{t, conn}
		c.send(auth)
		_, b, err := conn.Read(ctx)
		var ce websocket.CloseError
		if errors.As(err, &ce) {
			return false, ce.Code, ce.Reason
		}
		return err == nil && strings.Contains(string(b), `"hello"`), 0, ""
	}
	for _, v := range []any{nil, "0.11.0", "0.1.0-dev"} {
		auth := map[string]any{"type": "auth", "token": tok}
		if v != nil {
			auth["version"] = v
		}
		if ok, code, reason := try(auth); ok || code != 4004 || reason != "update Eris to 0.12.0" {
			t.Fatalf("app %v: hello %v, closed %d %q", v, ok, code, reason)
		}
	}
	for _, auth := range []map[string]any{
		{"type": "auth", "token": tok, "version": "0.12.0"},
		{"type": "auth", "token": tok, "version": "0.13.0"},
		{"type": "auth", "token": tok, "bot": true},
	} {
		if ok, code, _ := try(auth); !ok {
			t.Fatalf("%v: turned away (%d)", auth, code)
		}
	}
}
