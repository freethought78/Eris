package main

import (
	"errors"
	"slices"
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
	mu sync.Mutex
	q  map[int64][]int64 // room id -> member ids, the speaker first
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
