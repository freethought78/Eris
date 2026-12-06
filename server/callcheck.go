package main

// Who is in a call is what the call itself says (Dev Notes #234, #235).
// An app tells the server when it joins a room's voice, and that is what
// everyone sees; but the call is LiveKit's, and a voice token is all it
// takes to be in it. An app that never says so (changed, or one whose
// connection to the server dropped while its call went on) would be in a
// call that nobody sees it in: listening in, unseen. So the server looks at
// each call itself and puts the list right, whatever any app says:
//   - someone in a call and listed in none is shown in it;
//   - someone listed in another room's call is taken out of this one;
//   - someone who may no longer be in that room or its calls (removed,
//     banned, a room made private, roles changed) is taken out;
//   - someone shown this way leaves the list when the call no longer has
//     them (an app that crashed: no ghosts).
// Changes made in the last few seconds are left alone, since an app moving
// between calls says so a moment before or after it moves.
// LiveKit tells the server whenever someone joins or leaves a call (its
// webhook, on this PC only), and the check runs then, and again once that
// change has settled; a check every minute catches anything missed. Invisible
// members are shown in calls like anyone else (it only hides them from the
// members list).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	callCheckEvery = time.Minute // the safety net; LiveKit's word comes first
	callSettle     = 10 * time.Second
)

// serveHooks listens (on this PC only) for LiveKit's word that someone
// joined or left a call, checks it's signed with our key, and passes it on
// (lk.events). It returns the port.
func (lk *liveKit) serveHooks() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /lk-hook", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if !lk.signedHook(r.Header.Get("Authorization"), body) {
			http.Error(w, "not signed", http.StatusUnauthorized)
			return
		}
		var ev struct {
			Event string `json:"event"`
		}
		json.Unmarshal(body, &ev)
		lk.heard.Do(func() { log.Printf("voice: LiveKit tells us who joins and leaves calls") })
		if strings.HasPrefix(ev.Event, "participant_") || ev.Event == "room_finished" {
			select {
			case lk.events <- struct{}{}:
			default:
			}
		}
	})
	go http.Serve(ln, mux)
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// signedHook: LiveKit signs each call with a token (HS256, our secret)
// whose sha256 claim is the body's hash.
func (lk *liveKit) signedHook(auth string, body []byte) bool {
	parts := strings.Split(strings.TrimPrefix(auth, "Bearer "), ".")
	if len(parts) != 3 || lk.secret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(lk.secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var c struct {
		Sha256 string `json:"sha256"`
		Exp    int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &c) != nil || (c.Exp > 0 && time.Now().Unix() > c.Exp) {
		return false
	}
	sum := sha256.Sum256(body)
	return c.Sha256 == base64.StdEncoding.EncodeToString(sum[:])
}

// callers: who is in which room's call, as LiveKit has it (member id ->
// room id), and identities that aren't members at all. Those who joined
// in the last callSettle are left out: an app goes into the call a moment
// before it tells the server.
func (lk *liveKit) callers() (map[int64]int64, map[int64][]string, error) {
	var rooms struct {
		Rooms []struct {
			Name string `json:"name"`
		} `json:"rooms"`
	}
	if err := lk.admin("ListRooms", map[string]any{}, map[string]any{"roomList": true}, &rooms); err != nil {
		return nil, nil, err
	}
	in := map[int64]int64{}
	odd := map[int64][]string{}
	for _, r := range rooms.Rooms {
		// Only this server's calls: a shared LiveKit (roomPrefix) also holds
		// other servers', which are never looked at, let alone touched.
		if !strings.HasPrefix(r.Name, roomPrefix+"room-") {
			continue
		}
		roomID, err := strconv.ParseInt(strings.TrimPrefix(r.Name, roomPrefix+"room-"), 10, 64)
		if err != nil {
			continue
		}
		var ps struct {
			Participants []struct {
				Identity string          `json:"identity"`
				JoinedAt json.RawMessage `json:"joined_at"` // seconds (a number, or a string of one)
			} `json:"participants"`
		}
		if err := lk.admin("ListParticipants", map[string]any{"room": r.Name}, map[string]any{"room": r.Name, "roomAdmin": true}, &ps); err != nil {
			return nil, nil, err
		}
		for _, p := range ps.Participants {
			at, _ := strconv.ParseInt(strings.Trim(string(p.JoinedAt), `"`), 10, 64)
			if at > 0 && time.Since(time.Unix(at, 0)) < callSettle {
				continue
			}
			if id, err := strconv.ParseInt(p.Identity, 10, 64); err == nil {
				in[id] = roomID
			} else {
				odd[roomID] = append(odd[roomID], p.Identity)
			}
		}
	}
	return in, odd, nil
}

func (lk *liveKit) kick(roomID int64, identity string) error {
	return lk.admin("RemoveParticipant", map[string]any{"room": voiceRoom(roomID), "identity": identity},
		map[string]any{"room": voiceRoom(roomID), "roomAdmin": true}, nil)
}

// watchCalls checks the calls whenever LiveKit says one changed, again
// once that change has settled, and every minute regardless.
func (h *Hub) watchCalls() {
	every := callCheckEvery
	if h.lk.shared { // no webhook from a shared LiveKit: look more often
		every = 15 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	settled := time.NewTimer(time.Hour)
	settled.Stop()
	failing := false
	for {
		select {
		case <-h.done:
			return
		case <-t.C:
		case <-h.lk.events:
			settled.Reset(callSettle + time.Second)
		case <-settled.C:
		}
		if on, _ := h.lk.enabled(); !on {
			continue
		}
		in, odd, err := h.lk.callers()
		if err != nil {
			if !failing {
				log.Printf("calls: couldn't ask LiveKit who is in its calls: %v", err)
			}
			failing = true
			continue
		}
		if failing {
			log.Printf("calls: checking who is in calls again")
		}
		failing = false
		for room, ids := range odd {
			for _, id := range ids {
				log.Printf("calls: %q isn't a member: taken out of room %d's call", id, room)
				h.lk.kick(room, id)
			}
		}
		h.checkCalls(in, time.Now(), func(room, id int64) { h.lk.kick(room, strconv.FormatInt(id, 10)) })
	}
}

// checkCalls puts the list of who's in which call right by what the calls
// say (in: member id -> room id), taking people out with kick.
func (h *Hub) checkCalls(in map[int64]int64, now time.Time, kick func(room, id int64)) {
	h.mu.Lock()
	gone := []int64{}
	for id, room := range h.byCheck {
		switch {
		case h.voice[id] != room: // their app has said where it is since
			delete(h.byCheck, id)
		case in[id] != room:
			delete(h.byCheck, id)
			gone = append(gone, id)
		}
	}
	h.mu.Unlock()
	for _, id := range gone {
		if m, ok := h.store.ByID(id); ok {
			h.setVoice(m, 0)
		}
	}
	for id, room := range in {
		m, ok := h.store.ByID(id)
		if !ok || !h.store.roomExists(room) || !h.store.CanAccess(m, room) || h.store.callPerms(m, room)&PermConnect == 0 {
			log.Printf("calls: member %d may not be in room %d's call: taken out", id, room)
			kick(room, id)
			continue
		}
		h.mu.Lock()
		listed, at := h.voice[id], h.voiceAt[id]
		h.mu.Unlock()
		if listed == room || now.Sub(at) < callSettle {
			continue
		}
		if listed == 0 {
			log.Printf("calls: %s is in room %d's call without having said so: shown in it", m.Name, room)
			h.setVoice(m, room)
			h.mu.Lock()
			h.byCheck[id] = room
			h.mu.Unlock()
		} else {
			log.Printf("calls: %s is in room %d's call but listed in room %d's: taken out of %d", m.Name, room, listed, room)
			kick(room, id)
		}
	}
}
