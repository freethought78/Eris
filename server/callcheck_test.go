package main

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// LiveKit's word on calls is taken only when signed with our secret, for
// exactly the body it came with.
func TestCallHookSigned(t *testing.T) {
	lk := &liveKit{key: "k", secret: strings.Repeat("s", 32)}
	body := []byte(`{"event":"participant_joined"}`)
	sum := sha256.Sum256(body)
	tok, _ := signJWT(map[string]any{"iss": "k", "sha256": base64.StdEncoding.EncodeToString(sum[:]), "exp": time.Now().Add(time.Minute).Unix()}, lk.secret)
	if !lk.signedHook(tok, body) {
		t.Fatal("a signed hook was refused")
	}
	if lk.signedHook(tok, []byte(`{"event":"participant_left"}`)) {
		t.Fatal("a hook with another body was taken")
	}
	bad, _ := signJWT(map[string]any{"iss": "k", "sha256": base64.StdEncoding.EncodeToString(sum[:])}, strings.Repeat("x", 32))
	if lk.signedHook(bad, body) {
		t.Fatal("a hook signed with another secret was taken")
	}
}

// Who's in a call is what the call says (Dev Notes #234, #235): someone in
// a call without saying so is shown in it, invisible or not; someone listed
// in another call, or who may not be in that room, is taken out; changes
// still settling are left alone.
func TestCallCheck(t *testing.T) {
	s, owner, other := chatStore(t)
	h := newHub(s)
	rooms, _ := s.Rooms(owner)
	lobby := rooms[0].ID
	secret, _ := s.CreateRoom(owner, RoomSettings{Name: "secret", Private: "list"})
	second, _ := s.CreateRoom(owner, RoomSettings{Name: "second"})
	s.SetStatus(other.ID, "invisible")

	var kicked [][2]int64
	kick := func(room, id int64) { kicked = append(kicked, [2]int64{room, id}) }
	later := time.Now().Add(time.Minute)

	// In the lobby's call, never said so: shown there (invisible too).
	h.checkCalls(map[int64]int64{other.ID: lobby}, later, kick)
	if h.voice[other.ID] != lobby || len(kicked) != 0 {
		t.Fatalf("not shown in the call: voice %v, kicked %v", h.voice, kicked)
	}
	// Gone from the call it was shown in by the check (a crashed app): off the list.
	h.checkCalls(map[int64]int64{}, later, kick)
	if _, in := h.voice[other.ID]; in {
		t.Fatalf("a ghost stayed in the call: %v", h.voice)
	}
	h.setVoice(other, lobby) // their app says so this time
	h.checkCalls(map[int64]int64{}, later, kick)
	if h.voice[other.ID] != lobby {
		t.Fatalf("an app's own word was overruled before the call had them: %v", h.voice)
	}
	// Listed in the lobby's call but also in another one: out of that one.
	h.checkCalls(map[int64]int64{other.ID: second}, later, kick)
	if len(kicked) != 1 || kicked[0] != [2]int64{second, other.ID} || h.voice[other.ID] != lobby {
		t.Fatalf("not taken out of the other call: voice %v, kicked %v", h.voice, kicked)
	}
	// Just moved: left alone while it settles.
	h.setVoice(other, second)
	kicked = nil
	h.checkCalls(map[int64]int64{other.ID: lobby}, time.Now(), kick)
	if len(kicked) != 0 {
		t.Fatalf("a move still settling was acted on: %v", kicked)
	}
	// In a private room's call they aren't let into: out, at once.
	h.checkCalls(map[int64]int64{other.ID: secret}, time.Now(), kick)
	if len(kicked) != 1 || kicked[0] != [2]int64{secret, other.ID} {
		t.Fatalf("not taken out of a room they can't go in: %v", kicked)
	}
	// Not a member at all: out.
	kicked = nil
	h.checkCalls(map[int64]int64{999: lobby}, later, kick)
	if len(kicked) != 1 || kicked[0] != [2]int64{lobby, 999} {
		t.Fatalf("a stranger stayed in the call: %v", kicked)
	}
}
