package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// One account everywhere (DESIGN.md 16.36): a member registers their key;
// another device signs in with it as the same member (a session of its own);
// joining again with that key signs in instead of making a second member; a
// signature naming another server is refused; replacing the key signs every
// other session out.
func TestAccountKeys(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	keyNames = []string{"this-server"}
	srv := httptest.NewServer(routes(store, newHub(store)))
	defer srv.Close()

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubS := base64.RawURLEncoding.EncodeToString(pub)
	proof := func(k ed25519.PrivateKey, p string, name string) map[string]any {
		resp, err := http.Get(srv.URL + "/api/key/challenge")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var c struct{ Challenge string }
		json.NewDecoder(resp.Body).Decode(&c)
		sig := ed25519.Sign(k, []byte("eris-key|"+name+"|"+c.Challenge))
		return map[string]any{"pubkey": p, "challenge": c.Challenge, "sig": base64.RawURLEncoding.EncodeToString(sig)}
	}

	_, joined := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Bob"})
	token := joined["token"].(string)
	id := joined["member"].(map[string]any)["id"].(float64)
	if code, _ := post(t, srv.URL+"/api/key", token, proof(priv, pubS, "this-server")); code != 200 {
		t.Fatalf("registering the key: %d", code)
	}
	if code, _ := post(t, srv.URL+"/api/key/login", "", proof(priv, pubS, "another-server")); code == 200 {
		t.Fatal("a signature naming another server signed in here")
	}
	code, other := post(t, srv.URL+"/api/key/login", "", proof(priv, pubS, "this-server"))
	if code != 200 || other["member"].(map[string]any)["id"].(float64) != id || other["token"] == token {
		t.Fatalf("signing in with the key: %d %v", code, other)
	}
	again := proof(priv, pubS, "this-server")
	again["name"] = "Bob again"
	code, rejoined := post(t, srv.URL+"/api/join", "", again)
	if code != 200 || rejoined["member"].(map[string]any)["id"].(float64) != id {
		t.Fatalf("joining again with the key made another member: %d %v", code, rejoined)
	}
	if ms, _ := store.Members(); len(ms) != 1 {
		t.Fatalf("%d members, want 1", len(ms))
	}

	pub2, priv2, _ := ed25519.GenerateKey(rand.Reader)
	replace := proof(priv2, base64.RawURLEncoding.EncodeToString(pub2), "this-server")
	replace["replace"] = true
	if code, _ := post(t, srv.URL+"/api/key", token, replace); code != 200 {
		t.Fatalf("replacing the key: %d", code)
	}
	if _, ok := store.ByToken(other["token"].(string)); ok {
		t.Fatal("another device stayed signed in after the key was replaced")
	}
	if _, ok := store.ByToken(token); !ok {
		t.Fatal("the device that replaced the key was signed out")
	}
	if code, _ := post(t, srv.URL+"/api/key/login", "", proof(priv, pubS, "this-server")); code == 200 {
		t.Fatal("the old key still signs in")
	}
}

// One account everywhere (DESIGN.md 16.36): a second device doesn't join as a
// second member under the same name; it signs in with the account's link.
func TestJoinNameTaken(t *testing.T) {
	s, _, other := chatStore(t)
	if _, _, err := s.Join(" "+strings.ToUpper(other.Name)+" ", "", ""); !errors.Is(err, errNameTaken) {
		t.Fatalf("a second %q joined: %v", other.Name, err)
	}
	if _, _, err := s.Join(other.Name+" two", "", ""); err != nil {
		t.Fatalf("a different name was refused: %v", err)
	}
}
