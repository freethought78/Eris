package main

import (
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The mic queue (Dev Notes #60): a room's owner can make its call take
// turns. People raise their hand and wait in line; only the first in line
// (and those who run the room) can speak, and the speaker passes on with
// Next when they're done. Leaving the call takes you out of the line.
//
// The apps keep the microphones closed for those not up (so far the server
// doesn't stop a microphone itself).

type micQueues struct {
	mu   sync.Mutex
	q    map[int64][]int64   // room id -> member ids, the speaker first
	sent map[[2]int64]string // (room, member) -> the sources last given to LiveKit
}

func (s *Store) initMicQueue() error {
	if _, err := s.db.Exec(`ALTER TABLE rooms ADD COLUMN mic_queue INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	// PC sound (Dev Notes #220): members may mix their PC's sound into their
	// voice in the room's call (the app honours it; it rides on the voice).
	if _, err := s.db.Exec(`ALTER TABLE rooms ADD COLUMN pc_sound INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	// A room's topic, under its name (shown to everyone who can see the room).
	if _, err := s.db.Exec(`ALTER TABLE rooms ADD COLUMN topic TEXT NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

func (s *Store) pcSound(room int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT pc_sound FROM rooms WHERE id = ?`, room).Scan(&n)
	return n == 1
}

func (s *Store) micQueue(room int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT mic_queue FROM rooms WHERE id = ?`, room).Scan(&n)
	return n == 1
}

// queueOf: a room's line, a copy.
func (h *Hub) queueOf(room int64) []int64 {
	h.mq.mu.Lock()
	defer h.mq.mu.Unlock()
	return append([]int64{}, h.mq.q[room]...)
}

// queues: every line, for a hello.
func (h *Hub) queues(you Member) map[int64][]int64 {
	h.mq.mu.Lock()
	all := map[int64][]int64{}
	for r, q := range h.mq.q {
		all[r] = append([]int64{}, q...)
	}
	h.mq.mu.Unlock()
	for r := range all {
		if !h.store.CanAccess(you, r) {
			delete(all, r)
		}
	}
	return all
}

func (h *Hub) sendQueue(room int64) {
	h.toRoom(room, encode(map[string]any{"type": "queue", "room_id": room, "queue": h.queueOf(room)}))
}

// queueEdit changes a room's line with fn, and tells the room when it changed.
func (h *Hub) queueEdit(room int64, fn func([]int64) []int64) {
	h.mq.mu.Lock()
	if h.mq.q == nil {
		h.mq.q = map[int64][]int64{}
	}
	old := h.mq.q[room]
	q := fn(append([]int64{}, old...))
	changed := !slices.Equal(old, q)
	if len(q) == 0 {
		delete(h.mq.q, room)
	} else {
		h.mq.q[room] = q
	}
	h.mq.mu.Unlock()
	if changed {
		h.sendQueue(room)
	}
	h.enforceQueue(room)
}

// queueDrop takes someone out of a room's line (they left its call).
func (h *Hub) queueDrop(room, id int64) {
	h.queueEdit(room, func(q []int64) []int64 { return slices.DeleteFunc(q, func(x int64) bool { return x == id }) })
}

// queueClear empties a room's line (its queue was turned off, or it went).
func (h *Hub) queueClear(room int64) {
	h.queueEdit(room, func([]int64) []int64 { return nil })
}

// queueMsg: "queue-raise" and "queue-lower" (your own hand), "queue-next"
// (the speaker, or someone who runs the room, passes on) and "queue-remove"
// (someone who runs the room takes a person out of the line).
func (h *Hub) queueMsg(c *client, in inMsg) error {
	me, room := c.who(), in.RoomID
	if !h.store.micQueue(room) {
		return errors.New("this room's call doesn't take turns")
	}
	h.mu.Lock()
	inCall := h.voice[me.ID] == room
	h.mu.Unlock()
	runs := h.store.canChangeRoom(me, room) || h.store.canIn(me, room, PermMove)
	switch in.Type {
	case "queue-raise":
		if !inCall {
			return errors.New("join the call to raise your hand")
		}
		h.queueEdit(room, func(q []int64) []int64 {
			if !slices.Contains(q, me.ID) {
				q = append(q, me.ID)
			}
			return q
		})
	case "queue-lower":
		h.queueDrop(room, me.ID)
	case "queue-next":
		q := h.queueOf(room)
		if len(q) == 0 {
			return nil
		}
		if q[0] != me.ID && !runs {
			return errors.New("only the speaker, or someone who runs the room, passes on")
		}
		h.queueDrop(room, q[0])
	case "queue-remove":
		if !runs {
			return errors.New("only someone who runs the room takes people out of the line")
		}
		h.queueDrop(room, in.ID)
	}
	return nil
}

// --- The server's side of taking turns ---
//
// The apps keep the microphones of those not up closed; the server also has
// LiveKit take away their microphone (a modified app can't talk out of
// turn). It only changes the permissions of people already in the call,
// through LiveKit's admin API: never a call's token, and never while
// anyone joins.

// enforceQueue sets who in a room's call may send their microphone: when
// the room takes turns, the first in line and those who run the room.
func (h *Hub) enforceQueue(room int64) { h.applyCall(room, false) }

// applyCall gives those in a room's call what they may send now. force:
// permissions changed, so LiveKit hears it even for someone not seen
// before (their call's token may say otherwise).
func (h *Hub) applyCall(room int64, force bool) {
	if h.lk == nil {
		return
	}
	if on, _ := h.lk.enabled(); !on {
		return
	}
	turns := h.store.micQueue(room)
	line := h.queueOf(room)
	h.mu.Lock()
	var ids []int64
	for id, r := range h.voice {
		if r == room {
			ids = append(ids, id)
		}
	}
	h.mu.Unlock()
	for _, id := range ids {
		m, ok := h.store.ByID(id)
		if !ok {
			continue
		}
		sources := sourcesFor(h.store.callPerms(m, room))
		up := !turns || h.store.canChangeRoom(m, room) || h.store.canIn(m, room, PermMove) || (len(line) > 0 && line[0] == id)
		if !up {
			sources = slices.DeleteFunc(sources, func(s string) bool { return s == "microphone" })
		}
		if h.mq.setSources(room, id, sources, force) {
			go func(id int64, sources []string) {
				if err := h.lk.setSources(room, strconv.FormatInt(id, 10), sources); err != nil {
					log.Printf("turns: couldn't set member %d's microphone in room %d: %v", id, room, err)
				}
			}(id, sources)
		}
	}
}

// setSources notes what a member was last allowed to send in a room's
// call; it says whether that changed (only changes go to LiveKit).
func (q *micQueues) setSources(room, id int64, sources []string, force bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.sent == nil {
		q.sent = map[[2]int64]string{}
	}
	k := [2]int64{room, id}
	v := strings.Join(sources, ",")
	if old, ok := q.sent[k]; ok && old == v {
		return false
	}
	if _, ok := q.sent[k]; !ok && !lacksMic(sources) && !force {
		// First time we see them: only tell LiveKit when something is taken away.
		q.sent[k] = v
		return false
	}
	q.sent[k] = v
	return true
}

// lacksMic: whether a list lacks the microphone (something taken away).
func lacksMic(sources []string) bool { return !slices.Contains(sources, "microphone") }

// forget: someone left a room's call.
func (q *micQueues) forget(room, id int64) {
	q.mu.Lock()
	delete(q.sent, [2]int64{room, id})
	q.mu.Unlock()
}
