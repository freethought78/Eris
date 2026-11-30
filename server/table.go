package main

// Tables (DESIGN.md 12): one shared table per room, run by the server.
// Players send moves; the server applies them, keeps the table (saved in
// the database, so a game carries on another night), and sends each player
// only what they may see: their own hand's faces, and on the table only
// cards turned face up. Shuffles and dice are rolled here, so they're fair.
// The table doesn't know any game's rules: players keep them.

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

// Card is a card's two sides: names the app draws ("std:AS", "std:back:1"),
// or later a game pack's pictures.
type Card struct {
	Face string `json:"face"`
	Back string `json:"back"`
}

// Obj is one thing on the table, or in a hand.
type Obj struct {
	ID     int64   `json:"id"`
	Kind   string  `json:"kind"` // card, deck, die, token, note, board, piece (games.go)
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	R      float64 `json:"r"` // degrees
	Z      int64   `json:"z"`
	Locked bool    `json:"locked,omitempty"`
	Card
	Up    bool    `json:"up,omitempty"`    // a card face up
	Owner int64   `json:"owner,omitempty"` // a card in this member's hand
	Cards []Card  `json:"cards,omitempty"` // a deck's cards, the top last
	Sides int     `json:"sides,omitempty"` // a die; a board's squares a side
	Value int     `json:"value,omitempty"` // a die's number
	Size  float64 `json:"size,omitempty"`  // a board's squares' size
	Color string  `json:"color,omitempty"` // a token or die
	Text  string  `json:"text,omitempty"`  // a note, or a deck's name
}

// Table is a room's table.
type Table struct {
	Room   int64          `json:"room"`
	Objs   map[int64]*Obj `json:"objs"`
	NextID int64          `json:"next_id"`
	NextZ  int64          `json:"next_z"`
	undo   []snapshot     // moves to undo (games.go), not saved
}

// View is how one object looks to one player (no hidden faces, no deck
// contents).
type View struct {
	ID     int64   `json:"id"`
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	R      float64 `json:"r"`
	Z      int64   `json:"z"`
	Locked bool    `json:"locked,omitempty"`
	Face   string  `json:"face,omitempty"` // only when they may see it
	Back   string  `json:"back,omitempty"`
	Up     bool    `json:"up,omitempty"`
	Hand   bool    `json:"hand,omitempty"`  // in their own hand
	Count  int     `json:"count,omitempty"` // a deck's cards
	Sides  int     `json:"sides,omitempty"`
	Value  int     `json:"value,omitempty"`
	Size   float64 `json:"size,omitempty"`
	Color  string  `json:"color,omitempty"`
	Text   string  `json:"text,omitempty"`
}

func (o *Obj) view(viewer int64) (View, bool) {
	if o.Owner != 0 && o.Owner != viewer {
		return View{}, false // someone else's hand
	}
	v := View{ID: o.ID, Kind: o.Kind, X: o.X, Y: o.Y, R: o.R, Z: o.Z, Locked: o.Locked, Back: o.Back, Up: o.Up,
		Hand: o.Owner == viewer && viewer != 0, Sides: o.Sides, Value: o.Value, Size: o.Size, Color: o.Color, Text: o.Text}
	if o.Kind == "card" && (o.Up || v.Hand) {
		v.Face = o.Face
	}
	if o.Kind == "deck" {
		v.Count = len(o.Cards)
		if n := len(o.Cards); n > 0 {
			v.Back = o.Cards[n-1].Back
		}
	}
	return v, true
}

// rnd is a fair random number below n, from the system's random source.
func rnd(n int) int {
	var b [8]byte
	rand.Read(b[:])
	return int(binary.LittleEndian.Uint64(b[:]) % uint64(n))
}

func shuffleCards(c []Card) {
	for i := len(c) - 1; i > 0; i-- {
		j := rnd(i + 1)
		c[i], c[j] = c[j], c[i]
	}
}

func (t *Table) add(o *Obj) *Obj {
	t.NextID++
	t.NextZ++
	o.ID, o.Z = t.NextID, t.NextZ
	t.Objs[o.ID] = o
	return o
}

// Op is one move from a player.
type Op struct {
	Op     string    `json:"op"`
	IDs    []int64   `json:"ids,omitempty"`
	ID     int64     `json:"id,omitempty"`
	To     int64     `json:"to,omitempty"` // a deck to put cards on
	X      float64   `json:"x,omitempty"`
	Y      float64   `json:"y,omitempty"`
	Pos    []float64 `json:"pos,omitempty"` // x, y per id, for moving several
	By     float64   `json:"by,omitempty"`
	N      int       `json:"n,omitempty"`
	On     bool      `json:"on,omitempty"`
	Kind   string    `json:"kind,omitempty"`
	Sides  int       `json:"sides,omitempty"`
	Color  string    `json:"color,omitempty"`
	Text   string    `json:"text,omitempty"`
	Pack   string    `json:"pack,omitempty"`
	Bottom bool      `json:"bottom,omitempty"`
	Set    *Pack     `json:"set,omitempty"` // a game pack to set out (games.go)
}

// apply makes a player's move. players are those at the table (for
// dealing). It says what changed, and something to tell everyone.
func (t *Table) apply(by Member, op Op, players []int64, canClear bool) (changed []int64, removed []int64, say string, err error) {
	mine := func(o *Obj) bool { return o.Owner == 0 || o.Owner == by.ID }
	get := func(id int64) (*Obj, error) {
		o := t.Objs[id]
		if o == nil || !mine(o) {
			return nil, errors.New("that isn't on the table any more")
		}
		return o, nil
	}
	ids := op.IDs
	if op.ID != 0 {
		ids = append(ids, op.ID)
	}
	if len(ids) > 500 {
		return nil, nil, "", errors.New("too many at once")
	}
	switch op.Op {
	case "move": // to x, y (or pos for each), on top of everything
		for i, id := range ids {
			o, err := get(id)
			if err != nil || o.Locked {
				continue
			}
			x, y := op.X, op.Y
			if len(op.Pos) >= 2*(i+1) {
				x, y = op.Pos[2*i], op.Pos[2*i+1]
			}
			o.X, o.Y = clampXY(x, y)
			if op.On { // raise
				t.NextZ++
				o.Z = t.NextZ
			}
			changed = append(changed, id)
		}
	case "flip":
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Kind == "card" && o.Owner == 0 {
				o.Up = !o.Up
				changed = append(changed, id)
			}
		}
	case "rotate":
		for _, id := range ids {
			if o, err := get(id); err == nil && !o.Locked {
				o.R = float64((int(o.R+op.By)%360 + 360) % 360)
				changed = append(changed, id)
			}
		}
	case "lock":
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Owner == 0 {
				o.Locked = op.On
				changed = append(changed, id)
			}
		}
	case "delete":
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Owner == 0 {
				delete(t.Objs, id)
				removed = append(removed, id)
			}
		}
	case "roll":
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Kind == "die" {
				o.Value = 1 + rnd(o.Sides)
				o.R = float64(rnd(40) - 20)
				changed = append(changed, id)
			}
		}
		if len(changed) > 0 {
			say = fmt.Sprintf("%s rolled %s", by.Name, t.dice(changed))
		}
	case "set": // a die's number, a note's text
		if o, err := get(op.ID); err == nil {
			if o.Kind == "die" && op.N >= 1 && op.N <= o.Sides {
				o.Value = op.N
			}
			if o.Kind == "note" || o.Kind == "deck" || o.Kind == "token" || o.Kind == "piece" {
				o.Text = trimRunes(op.Text, 200)
			}
			changed = append(changed, o.ID)
		}
	case "shuffle":
		if o, err := get(op.ID); err == nil && o.Kind == "deck" {
			shuffleCards(o.Cards)
			changed = append(changed, o.ID)
			say = by.Name + " shuffled " + deckName(o)
		}
	case "draw": // the top (or bottom) n cards of a deck: to your hand, or onto the table at x, y
		d, err := get(op.ID)
		if err != nil || d.Kind != "deck" {
			return nil, nil, "", errors.New("that isn't a deck")
		}
		n := max(op.N, 1)
		for i := 0; i < n && len(d.Cards) > 0; i++ {
			var c Card
			if op.Bottom {
				c, d.Cards = d.Cards[0], d.Cards[1:]
			} else {
				c, d.Cards = d.Cards[len(d.Cards)-1], d.Cards[:len(d.Cards)-1]
			}
			o := &Obj{Kind: "card", Card: c, X: d.X, Y: d.Y}
			if op.On { // to the table
				o.X, o.Y = clampXY(op.X+float64(i)*20, op.Y)
			} else {
				o.Owner = by.ID
			}
			changed = append(changed, t.add(o).ID)
		}
		changed = append(changed, d.ID)
		if !op.On {
			say = fmt.Sprintf("%s drew %s from %s", by.Name, cards(len(changed)-1), deckName(d))
		}
	case "deal": // n cards to each player at the table, into their hands
		d, err := get(op.ID)
		if err != nil || d.Kind != "deck" {
			return nil, nil, "", errors.New("that isn't a deck")
		}
		n := max(op.N, 1)
		dealt := 0
		for i := 0; i < n; i++ {
			for _, p := range players {
				if len(d.Cards) == 0 {
					break
				}
				c := d.Cards[len(d.Cards)-1]
				d.Cards = d.Cards[:len(d.Cards)-1]
				changed = append(changed, t.add(&Obj{Kind: "card", Card: c, Owner: p, X: d.X, Y: d.Y}).ID)
				dealt++
			}
		}
		changed = append(changed, d.ID)
		say = fmt.Sprintf("%s dealt %d to each of %d players from %s", by.Name, n, len(players), deckName(d))
	case "todeck": // cards onto a deck (on top, or at the bottom)
		d, err := get(op.To)
		if err != nil || d.Kind != "deck" {
			return nil, nil, "", errors.New("that isn't a deck")
		}
		for _, id := range ids {
			o, err := get(id)
			if err != nil || o.Kind != "card" {
				continue
			}
			if op.Bottom {
				d.Cards = append([]Card{o.Card}, d.Cards...)
			} else {
				d.Cards = append(d.Cards, o.Card)
			}
			delete(t.Objs, id)
			removed = append(removed, id)
		}
		changed = append(changed, d.ID)
	case "stack": // cards into a new deck, where the first one is
		var first *Obj
		var cs []Card
		for _, id := range ids {
			o, err := get(id)
			if err != nil || o.Kind != "card" {
				continue
			}
			if first == nil {
				first = o
			}
			cs = append(cs, o.Card)
			delete(t.Objs, id)
			removed = append(removed, id)
		}
		if first == nil {
			return nil, nil, "", errors.New("no cards to stack")
		}
		changed = append(changed, t.add(&Obj{Kind: "deck", X: first.X, Y: first.Y, Cards: cs}).ID)
	case "hand": // cards from the table into your hand
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Kind == "card" && o.Owner == 0 && !o.Locked {
				o.Owner, o.Up = by.ID, false
				changed = append(changed, id)
			}
		}
	case "play": // a card from your hand onto the table at x, y (face up with on)
		if o, err := get(op.ID); err == nil && o.Owner == by.ID {
			o.Owner, o.Up = 0, op.On
			o.X, o.Y = clampXY(op.X, op.Y)
			t.NextZ++
			o.Z = t.NextZ
			changed = append(changed, o.ID)
		}
	case "gather": // every card (table and hands) back into this deck, shuffled
		d, err := get(op.ID)
		if err != nil || d.Kind != "deck" {
			return nil, nil, "", errors.New("that isn't a deck")
		}
		for id, o := range t.Objs {
			if o.Kind == "card" {
				d.Cards = append(d.Cards, o.Card)
				delete(t.Objs, id)
				removed = append(removed, id)
			}
		}
		shuffleCards(d.Cards)
		changed = append(changed, d.ID)
		say = by.Name + " gathered every card into " + deckName(d) + " and shuffled it"
	case "add": // a die, token or note at x, y
		o := &Obj{Kind: op.Kind, Color: op.Color}
		o.X, o.Y = clampXY(op.X, op.Y)
		switch op.Kind {
		case "die":
			o.Sides = op.Sides
			if o.Sides < 2 || o.Sides > 100 {
				o.Sides = 6
			}
			o.Value = 1 + rnd(o.Sides)
		case "token", "note":
			o.Text = trimRunes(op.Text, 200)
		default:
			return nil, nil, "", errors.New("you can add a die, a token or a note")
		}
		changed = append(changed, t.add(o).ID)
	case "setup": // a built-in set at x, y
		added, err := t.setup(op.Pack, op.X, op.Y)
		if err != nil {
			return nil, nil, "", err
		}
		changed = added
		say = by.Name + " set out " + packNames[op.Pack]
	case "pack": // a game pack from a file, at x, y
		if op.Set == nil {
			return nil, nil, "", errors.New("no game pack")
		}
		added, err := t.setPack(*op.Set, op.X, op.Y)
		if err != nil {
			return nil, nil, "", err
		}
		changed = added
		say = by.Name + " set out " + trimRunes(cmpOr(strings.TrimSpace(op.Set.Name), "a game pack"), 60)
	case "clear":
		if !canClear {
			return nil, nil, "", errors.New("only the room's owner, the server's owner and admins clear the table")
		}
		for id := range t.Objs {
			removed = append(removed, id)
		}
		t.Objs = map[int64]*Obj{}
		say = by.Name + " cleared the table"
	default:
		return nil, nil, "", fmt.Errorf("unknown move %q", op.Op)
	}
	return changed, removed, say, nil
}

func clampXY(x, y float64) (float64, float64) {
	const lim = 20000
	return min(max(x, -lim), lim), min(max(y, -lim), lim)
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func cards(n int) string {
	if n == 1 {
		return "a card"
	}
	return fmt.Sprintf("%d cards", n)
}

func deckName(d *Obj) string {
	if d.Text != "" {
		return d.Text
	}
	return "the deck"
}

func (t *Table) dice(ids []int64) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		o := t.Objs[id]
		out += fmt.Sprintf("%d (d%d)", o.Value, o.Sides)
	}
	return out
}

var packNames = map[string]string{"cards": "a deck of cards", "cards-jokers": "a deck of cards with jokers", "dice": "dice and tokens",
	"checkers": "checkers", "chess": "chess"}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// setup lays out a built-in set (the app draws these; no pictures needed).
func (t *Table) setup(pack string, x, y float64) ([]int64, error) {
	var ids []int64
	switch pack {
	case "cards", "cards-jokers":
		var cs []Card
		for _, s := range []string{"S", "H", "D", "C"} {
			for _, r := range []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"} {
				cs = append(cs, Card{Face: "std:" + r + s, Back: "std:back:1"})
			}
		}
		if pack == "cards-jokers" {
			cs = append(cs, Card{Face: "std:JK1", Back: "std:back:1"}, Card{Face: "std:JK2", Back: "std:back:1"})
		}
		shuffleCards(cs)
		ids = append(ids, t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: cs, Text: "the deck"}).ID)
	case "checkers":
		ids = t.checkers(x, y)
	case "chess":
		ids = t.chess(x, y)
	case "dice":
		for i, s := range []int{4, 6, 6, 8, 10, 12, 20} {
			o := &Obj{Kind: "die", Sides: s, X: x + float64(i)*70, Y: y, Color: "#f5f5f5"}
			o.Value = 1 + rnd(s)
			ids = append(ids, t.add(o).ID)
		}
		for i, c := range []string{"#e94560", "#4ecca3", "#5b7fe0", "#f0a500"} {
			for j := 0; j < 5; j++ {
				ids = append(ids, t.add(&Obj{Kind: "token", Color: c, X: x + float64(i)*70, Y: y + 90 + float64(j)*8}).ID)
			}
		}
	default:
		return nil, fmt.Errorf("unknown set %q", pack)
	}
	return ids, nil
}

// hands is how many cards each player holds.
func (t *Table) hands() map[int64]int {
	out := map[int64]int{}
	for _, o := range t.Objs {
		if o.Owner != 0 {
			out[o.Owner]++
		}
	}
	return out
}

func (t *Table) views(viewer int64) []View {
	out := make([]View, 0, len(t.Objs))
	for _, o := range t.Objs {
		if v, ok := o.view(viewer); ok {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Z < out[j].Z })
	return out
}

// --- Store: one row per room's table ---

func (s *Store) initTables() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS tables (room_id INTEGER PRIMARY KEY, state TEXT NOT NULL, updated INTEGER NOT NULL)`); err != nil {
		return err
	}
	// A room has a table only once its owner puts one in (Dev Notes #78).
	// Rooms whose table was already used keep it.
	if _, err := s.db.Exec(`ALTER TABLE rooms ADD COLUMN has_table INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
		return nil
	}
	_, err := s.db.Exec(`UPDATE rooms SET has_table = 1 WHERE id IN (SELECT room_id FROM tables)`)
	return err
}

func (s *Store) hasTable(room int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT has_table FROM rooms WHERE id = ?`, room).Scan(&n)
	return n == 1
}

// tableAddRemove puts a table in a room, or takes it away (and what was on
// it: putting one back gives a fresh table). The room's owner, the server's
// owner and admins only.
func (h *Hub) tableAddRemove(c *client, in inMsg) {
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	room := in.RoomID
	if !h.store.roomExists(room) || !(h.store.canChangeRoom(c.who(), room) || h.store.canIn(c.who(), room, PermManageTables)) {
		fail(errors.New("only the room's owner, or someone who manages tables, adds or removes its table"))
		return
	}
	if in.Type == "table-add" {
		h.store.db.Exec(`UPDATE rooms SET has_table = 1 WHERE id = ?`, room)
	} else {
		h.tb.mu.Lock()
		for o := range h.tb.at[room] {
			o.send <- encode(map[string]any{"type": "table-removed", "room_id": room})
		}
		h.tb.mu.Unlock()
		h.dropTable(room)
		h.store.db.Exec(`UPDATE rooms SET has_table = 0 WHERE id = ?`, room)
	}
	h.sendRooms()
}

func (s *Store) loadTable(room int64) *Table {
	t := &Table{Room: room, Objs: map[int64]*Obj{}}
	var state string
	if s.db.QueryRow(`SELECT state FROM tables WHERE room_id = ?`, room).Scan(&state) == nil {
		if err := json.Unmarshal([]byte(state), t); err != nil {
			log.Printf("table in room %d: %v (starting it empty)", room, err)
			t = &Table{Room: room, Objs: map[int64]*Obj{}}
		}
		if t.Objs == nil {
			t.Objs = map[int64]*Obj{}
		}
	}
	return t
}

func (s *Store) saveTable(t *Table) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO tables (room_id, state, updated) VALUES (?, ?, ?)`, t.Room, string(b), time.Now().Unix())
	return err
}

// --- Hub: who's at which table, moves in, views out ---

type tables struct {
	mu     sync.Mutex
	open   map[int64]*Table           // loaded tables, by room
	at     map[int64]map[*client]bool // who's at each table
	dirty  map[int64]bool             // to save
	saving bool
}

func (h *Hub) tableAt(room int64) *Table {
	if h.tb.open == nil {
		h.tb.open, h.tb.at, h.tb.dirty = map[int64]*Table{}, map[int64]map[*client]bool{}, map[int64]bool{}
	}
	t := h.tb.open[room]
	if t == nil {
		t = h.store.loadTable(room)
		h.tb.open[room] = t
	}
	return t
}

// players is who's at a room's table (members, once each, in order).
func (h *Hub) players(room int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for c := range h.tb.at[room] {
		id := c.who().ID
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (h *Hub) tableMsg(c *client, in inMsg) {
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	room := in.RoomID
	m := c.who()
	if in.Type != "table-close" && (!h.store.roomExists(room) || !h.store.CanAccess(m, room)) {
		fail(errLocked)
		return
	}
	h.tb.mu.Lock()
	defer h.tb.mu.Unlock()
	switch in.Type {
	case "table-open":
		if !h.store.hasTable(room) {
			fail(errors.New("this room has no table"))
			return
		}
		t := h.tableAt(room)
		if h.tb.at[room] == nil {
			h.tb.at[room] = map[*client]bool{}
		}
		h.tb.at[room][c] = true
		c.send <- encode(map[string]any{"type": "table", "room_id": room, "objs": t.views(m.ID), "hands": t.hands(), "players": h.players(room)})
		h.tablePlayers(room)
	case "table-close":
		h.leaveTable(c, room)
	case "table-pointer": // where someone's pointer is (not kept)
		var p struct{ X, Y float64 }
		if json.Unmarshal(in.Data, &p) != nil || !h.tb.at[room][c] {
			return
		}
		msg := encode(map[string]any{"type": "table-pointer", "room_id": room, "member": m.ID, "x": p.X, "y": p.Y})
		for o := range h.tb.at[room] {
			if o.who().ID != m.ID {
				select {
				case o.send <- msg:
				default:
				}
			}
		}
	case "table-op":
		if !h.tb.at[room][c] {
			fail(errors.New("open the table first"))
			return
		}
		var op Op
		if err := json.Unmarshal(in.Data, &op); err != nil {
			fail(errors.New("a move the server doesn't understand"))
			return
		}
		t := h.tableAt(room)
		runs := h.store.canChangeRoom(m, room) || h.store.canIn(m, room, PermManageTables)
		switch op.Op {
		case "export": // the table as a game pack, for whoever runs it (it shows face-down cards and decks' order)
			if !runs {
				fail(errors.New("only the room's owner, or someone who manages tables, saves the table as a game pack"))
				return
			}
			c.send <- encode(map[string]any{"type": "table-pack", "room_id": room, "pack": t.export(op.Text)})
			return
		case "undo":
			say, err := t.undoLast(m)
			if err != nil {
				fail(err)
				return
			}
			h.tableAll(room, t, say)
			h.tableDirty(room)
			return
		}
		noted := t.snap(m, op)
		changed, removed, say, err := t.apply(m, op, h.players(room), runs)
		if err != nil || len(changed)+len(removed) == 0 {
			if noted {
				t.unsnap()
			}
			if err != nil {
				fail(err)
			}
			return
		}
		h.tableUpdate(room, t, changed, removed, say, op.Op)
		h.tableDirty(room)
	}
}

// tableDirty: the room's table changed; it's saved a little later.
func (h *Hub) tableDirty(room int64) {
	h.tb.dirty[room] = true
	if !h.tb.saving {
		h.tb.saving = true
		time.AfterFunc(2*time.Second, h.saveTables)
	}
}

// tableAll sends everyone at the table all of it again (after an undo).
func (h *Hub) tableAll(room int64, t *Table, say string) {
	hands := t.hands()
	for c := range h.tb.at[room] {
		msg := encode(map[string]any{"type": "table", "room_id": room, "objs": t.views(c.who().ID), "hands": hands, "players": h.players(room), "say": say, "keep": true})
		select {
		case c.send <- msg:
		default:
		}
	}
}

// tableUpdate sends everyone at the table what changed, as they may see it.
func (h *Hub) tableUpdate(room int64, t *Table, changed, removed []int64, say, op string) {
	hands := t.hands()
	for c := range h.tb.at[room] {
		viewer := c.who().ID
		views := []View{}
		gone := append([]int64{}, removed...)
		for _, id := range changed {
			o := t.Objs[id]
			if o == nil {
				gone = append(gone, id)
				continue
			}
			if v, ok := o.view(viewer); ok {
				views = append(views, v)
			} else {
				gone = append(gone, id) // went into someone else's hand
			}
		}
		msg := encode(map[string]any{"type": "table-update", "room_id": room, "objs": views, "removed": gone, "hands": hands, "say": say, "op": op})
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (h *Hub) tablePlayers(room int64) {
	msg := encode(map[string]any{"type": "table-players", "room_id": room, "players": h.players(room)})
	for c := range h.tb.at[room] {
		select {
		case c.send <- msg:
		default:
		}
	}
}

// leaveTable takes a connection away from a table (closed, or gone).
func (h *Hub) leaveTable(c *client, room int64) {
	if h.tb.at[room] == nil || !h.tb.at[room][c] {
		return
	}
	delete(h.tb.at[room], c)
	h.tablePlayers(room)
	if len(h.tb.at[room]) == 0 {
		delete(h.tb.at, room)
		if t := h.tb.open[room]; t != nil {
			h.store.saveTable(t)
			delete(h.tb.dirty, room)
			delete(h.tb.open, room)
		}
	}
}

func (h *Hub) leaveTables(c *client) {
	h.tb.mu.Lock()
	defer h.tb.mu.Unlock()
	for room := range h.tb.at {
		h.leaveTable(c, room)
	}
}

func (h *Hub) saveTables() {
	h.tb.mu.Lock()
	defer h.tb.mu.Unlock()
	h.tb.saving = false
	for room := range h.tb.dirty {
		if t := h.tb.open[room]; t != nil {
			if err := h.store.saveTable(t); err != nil {
				log.Printf("saving the table in room %d: %v", room, err)
			}
		}
		delete(h.tb.dirty, room)
	}
}

// dropTable forgets a deleted room's table.
func (h *Hub) dropTable(room int64) {
	h.tb.mu.Lock()
	defer h.tb.mu.Unlock()
	delete(h.tb.open, room)
	delete(h.tb.at, room)
	delete(h.tb.dirty, room)
	h.store.db.Exec(`DELETE FROM tables WHERE room_id = ?`, room)
}
