package main

// Seats and turns at a table (DESIGN.md 14): a game suggests how many seats
// (2 for chess, 4 for Ludo); people sit in any free seat, and more can be
// added. Turns go round the seats, with End my turn. A table's switch: Off
// (anyone moves anything) or Strict (only the player whose turn it is moves
// things; the others look, point and talk). Anyone can nudge the player whose
// turn it is.

import (
	"errors"
	"fmt"
	"time"
)

// Seat is one place at the table: who sits there (0: free) and their colour.
type Seat struct {
	Member int64  `json:"member,omitempty"`
	Color  string `json:"color"`
}

var seatColors = []string{"#e94560", "#5b7fe0", "#4ecca3", "#f0a500", "#b267e6", "#3fd0d4", "#ff8a3d", "#9ccc65", "#ef6fb2", "#c9c9c9"}

const maxSeats = 10

// seatsFor: how many seats a built-in game suggests.
var seatsFor = map[string]int{"chess": 2, "checkers": 2}

// suggestSeats gives a table its game's seats, if it has none yet.
func (t *Table) suggestSeats(n int) {
	for len(t.Seats) < n && len(t.Seats) < maxSeats {
		t.Seats = append(t.Seats, Seat{Color: seatColors[len(t.Seats)%len(seatColors)]})
	}
	if t.Turn >= len(t.Seats) {
		t.Turn = 0
	}
}

// seatOf: the seat a member sits in (-1: none).
func (t *Table) seatOf(id int64) int {
	for i, s := range t.Seats {
		if s.Member == id {
			return i
		}
	}
	return -1
}

// whoseTurn: the member whose turn it is (0: nobody sits there, or no seats).
func (t *Table) whoseTurn() int64 {
	if t.Turn < 0 || t.Turn >= len(t.Seats) {
		return 0
	}
	return t.Seats[t.Turn].Member
}

// nextTurn passes the turn to the next seat someone sits in.
func (t *Table) nextTurn() {
	for i := 1; i <= len(t.Seats); i++ {
		j := (t.Turn + i) % len(t.Seats)
		if t.Seats[j].Member != 0 {
			t.Turn = j
			return
		}
	}
}

// mayMove: with Strict turns, only the player whose turn it is (and those
// who run the table) change things.
func (t *Table) mayMove(m Member, runs bool) error {
	if !t.TurnLock || runs || len(t.Seats) == 0 {
		return nil
	}
	who := t.whoseTurn()
	if who == 0 || who == m.ID {
		return nil
	}
	return errors.New("it's not your turn (this table takes turns strictly)")
}

// seatOp handles sitting, standing, seats, turns and nudges; it says what
// to tell everyone ("" when nothing changed for the table).
func (t *Table) seatOp(m Member, op Op, runs bool, name func(int64) string) (say string, err error) {
	switch op.Op {
	case "sit": // in seat N (or the first free one, N < 0)
		if t.seatOf(m.ID) >= 0 {
			t.Seats[t.seatOf(m.ID)].Member = 0 // moving to another seat
		}
		n := op.N
		if n < 0 || n >= len(t.Seats) || t.Seats[n].Member != 0 {
			n = -1
			for i, s := range t.Seats {
				if s.Member == 0 {
					n = i
					break
				}
			}
		}
		if n < 0 {
			if len(t.Seats) >= maxSeats {
				return "", errors.New("every seat is taken")
			}
			t.suggestSeats(len(t.Seats) + 1)
			n = len(t.Seats) - 1
		}
		t.Seats[n].Member = m.ID
		return fmt.Sprintf("%s sat down", m.Name), nil
	case "stand":
		if i := t.seatOf(m.ID); i >= 0 {
			t.Seats[i].Member = 0
			if t.Turn == i {
				t.nextTurn()
			}
			return fmt.Sprintf("%s stood up", m.Name), nil
		}
		return "", nil
	case "seats": // how many seats (not fewer than are sat in)
		n := min(max(op.N, 0), maxSeats)
		taken := 0
		for i, s := range t.Seats {
			if s.Member != 0 {
				taken = i + 1
			}
		}
		n = max(n, taken)
		if n > len(t.Seats) {
			t.suggestSeats(n)
		} else {
			t.Seats = t.Seats[:n]
		}
		if t.Turn >= len(t.Seats) {
			t.Turn = 0
		}
		return fmt.Sprintf("%s set %d seats", m.Name, n), nil
	case "turn-end":
		if t.whoseTurn() != m.ID && !runs {
			return "", errors.New("it's not your turn to end")
		}
		t.nextTurn()
		if who := t.whoseTurn(); who != 0 {
			return fmt.Sprintf("%s's turn", name(who)), nil
		}
		return "", nil
	case "turn-set": // whose turn it is (a seat), for those who run the table or anyone when turns are free
		if t.TurnLock && !runs {
			return "", errors.New("only those who run the table change whose turn it is")
		}
		if op.N < 0 || op.N >= len(t.Seats) {
			return "", errors.New("no such seat")
		}
		t.Turn = op.N
		if who := t.whoseTurn(); who != 0 {
			return fmt.Sprintf("%s's turn", name(who)), nil
		}
		return "", nil
	case "seat-remove": // a seat taken away (whoever runs the table)
		if !runs {
			return "", errors.New("only those who run the table remove seats")
		}
		who := int64(0)
		if op.N >= 0 && op.N < len(t.Seats) {
			who = t.Seats[op.N].Member
		}
		if err := t.removeSeat(op.N); err != nil {
			return "", err
		}
		if who != 0 {
			return fmt.Sprintf("%s took away %s's seat", m.Name, name(who)), nil
		}
		return m.Name + " took away a seat", nil
	case "turns-lock": // Strict (on) or Off
		if !runs && t.seatOf(m.ID) < 0 {
			return "", errors.New("sit at the table (or run it) to change how turns work")
		}
		t.TurnLock = op.On
		if op.On {
			return m.Name + " made turns strict: only the player whose turn it is moves things", nil
		}
		return m.Name + " made turns free: anyone moves things", nil
	}
	return "", fmt.Errorf("unknown move %q", op.Op)
}

var seatOps = map[string]bool{"sit": true, "stand": true, "seats": true, "seat-remove": true, "turn-end": true, "turn-set": true, "turns-lock": true}

// tableState is what everyone sees about seats and turns.
func (t *Table) tableState() map[string]any {
	seats := t.Seats
	if seats == nil {
		seats = []Seat{}
	}
	return map[string]any{"seats": seats, "turn": t.Turn, "lock": t.TurnLock, "games": t.Games, "chips": t.chipsSeen, "pack_rules": t.PackRules, "moderator": t.Moderator}
}

// withState adds the table's seats and turns to a message.
func withState(t *Table, m map[string]any) map[string]any {
	for k, v := range t.tableState() {
		m[k] = v
	}
	return m
}

// Clock is a chess clock: each seat's time left, which seat's is running
// (-1: paused) and since when (unix ms). The apps count down from that.
type Clock struct {
	Left    []int64 `json:"left"`
	Running int     `json:"running"`
	Since   int64   `json:"since,omitempty"`
}

// run stops the running time and starts seat n's (n < 0: pause).
func (c *Clock) run(n, seats int) {
	now := time.Now().UnixMilli()
	if c.Running >= 0 && c.Running < len(c.Left) {
		c.Left[c.Running] = max(0, c.Left[c.Running]-(now-c.Since))
	}
	for len(c.Left) < seats {
		c.Left = append(c.Left, c.Left[0])
	}
	c.Running, c.Since = -1, 0
	if n >= 0 && n < len(c.Left) {
		c.Running, c.Since = n, now
	}
}

// clocksFollow: when a turn ends, a running clock passes to the next player.
func (t *Table) clocksFollow() []int64 {
	var ids []int64
	for id, o := range t.Objs {
		if o.Kind == "clock" && o.Clock != nil && o.Clock.Running >= 0 {
			o.Clock.run(t.Turn, len(t.Seats))
			ids = append(ids, id)
		}
	}
	return ids
}

// removeSeat takes a seat away (whoever runs the table: Dev Notes #146);
// whoever sat there stands up, and turns go on round the seats left.
func (t *Table) removeSeat(n int) error {
	if n < 0 || n >= len(t.Seats) {
		return errors.New("no such seat")
	}
	t.Seats = append(t.Seats[:n], t.Seats[n+1:]...)
	switch {
	case len(t.Seats) == 0:
		t.Turn = 0
	case t.Turn > n:
		t.Turn--
	case t.Turn == n:
		t.Turn %= len(t.Seats)
	}
	return nil
}
