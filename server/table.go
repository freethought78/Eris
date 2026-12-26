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
	"slices"
	"sort"
	"strconv"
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
	// Boards and pieces (boards.go, gamesets.go): a board's drawing, a
	// piece's other side (it flips: Reversi), its writing's colour, and a
	// bag's piece and how many are left (-1: as many as you like).
	Board *BoardSpec `json:"board,omitempty"`
	Alt   string     `json:"alt,omitempty"`
	Ink   string     `json:"ink,omitempty"`
	Holds *Obj       `json:"holds,omitempty"`
	Left  int        `json:"left,omitempty"`
	// Counters (Value), score sheets (member id -> points) and chess clocks.
	Scores map[string]int `json:"scores,omitempty"`
	Clock  *Clock         `json:"clock,omitempty"`
}

// Table is a room's table.
type Table struct {
	Room      int64             `json:"room"`
	Objs      map[int64]*Obj    `json:"objs"`
	NextID    int64             `json:"next_id"`
	NextZ     int64             `json:"next_z"`
	Undo      []snapshot        `json:"undo,omitempty"` // moves to undo, and undone moves to redo (games.go)
	Redo      []snapshot        `json:"redo,omitempty"`
	redoSaved []snapshot        // the redo list a move just ended, back if the move fails
	Seats     []Seat            `json:"seats,omitempty"` // seats and turns (seats.go)
	Turn      int               `json:"turn"`
	TurnLock  bool              `json:"turn_lock,omitempty"` // Strict: only the player whose turn it is moves things
	Games     []string          `json:"games,omitempty"`     // the built-in games set out (their rules: the Rules panel)
	Chips     *Chips            `json:"chips,omitempty"`     // play money at this table (chips.go)
	backNext  string            // the back colour for decks being set out
	chipsSeen map[string]any    // the chips as sent (chips.go chipsView), set before each send
	PackRules map[string]string `json:"pack_rules,omitempty"` // game packs' rules, by the pack's name (the Rules panel)
	// Moderator: the member who runs a hidden-information game (Werewolf,
	// Mafia) without playing: they see every face-down card on the table and
	// every hand (DESIGN.md 12.9).
	Moderator int64 `json:"moderator,omitempty"`
}

// View is how one object looks to one player (no hidden faces, no deck
// contents).
type View struct {
	ID     int64          `json:"id"`
	Kind   string         `json:"kind"`
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	R      float64        `json:"r"`
	Z      int64          `json:"z"`
	Locked bool           `json:"locked,omitempty"`
	Face   string         `json:"face,omitempty"` // only when they may see it
	Seen   bool           `json:"seen,omitempty"` // a face-down card's face, shown only to the moderator
	Back   string         `json:"back,omitempty"`
	Up     bool           `json:"up,omitempty"`
	Hand   bool           `json:"hand,omitempty"`  // in their own hand
	Count  int            `json:"count,omitempty"` // a deck's cards
	Sides  int            `json:"sides,omitempty"`
	Value  int            `json:"value,omitempty"`
	Size   float64        `json:"size,omitempty"`
	Color  string         `json:"color,omitempty"`
	Text   string         `json:"text,omitempty"`
	Board  *BoardSpec     `json:"board,omitempty"`
	Alt    string         `json:"alt,omitempty"`
	Ink    string         `json:"ink,omitempty"`
	Holds  *Obj           `json:"holds,omitempty"`
	Left   int            `json:"left,omitempty"`
	Scores map[string]int `json:"scores,omitempty"`
	Clock  *Clock         `json:"clock,omitempty"`
}

func (o *Obj) view(viewer int64) (View, bool) {
	if o.Owner != 0 && o.Owner != viewer {
		return View{}, false // someone else's hand
	}
	v := View{ID: o.ID, Kind: o.Kind, X: o.X, Y: o.Y, R: o.R, Z: o.Z, Locked: o.Locked, Back: o.Back, Up: o.Up,
		Hand: o.Owner == viewer && viewer != 0, Sides: o.Sides, Value: o.Value, Size: o.Size, Color: o.Color, Text: o.Text,
		Board: o.Board, Alt: o.Alt, Ink: o.Ink, Holds: o.Holds, Left: o.Left, Scores: o.Scores, Clock: o.Clock}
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
	case "flip": // a card over, or a two-sided piece (Reversi)
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Kind == "card" && o.Owner == 0 {
				o.Up = !o.Up
				changed = append(changed, id)
			} else if err == nil && o.Kind == "piece" && o.Alt != "" {
				o.Color, o.Alt = o.Alt, o.Color
				changed = append(changed, id)
			}
		}
	case "merge": // decks into one (To)
		ch, rm, err := t.merge(by, ids, op.To)
		if err != nil {
			return nil, nil, "", err
		}
		changed, removed = ch, rm
		say = by.Name + " put the decks together and shuffled them"
	case "split": // a deck sorted out by its cards' backs
		ch, err := t.splitBacks(op.ID)
		if err != nil {
			return nil, nil, "", err
		}
		changed = ch
		say = by.Name + " sorted the cards out by their backs"
	case "count": // a counter up or down by N
		if o, err := get(op.ID); err == nil && o.Kind == "counter" {
			o.Value += op.N
			changed = append(changed, o.ID)
		}
	case "score": // N points to a member (To) on a score sheet
		if o, err := get(op.ID); err == nil && o.Kind == "scores" {
			if o.Scores == nil {
				o.Scores = map[string]int{}
			}
			o.Scores[strconv.FormatInt(op.To, 10)] += op.N
			changed = append(changed, o.ID)
		}
	case "clock": // start seat N's time (N < 0: pause), or reset to N minutes (On)
		if o, err := get(op.ID); err == nil && o.Kind == "clock" && o.Clock != nil {
			if op.On {
				for i := range o.Clock.Left {
					o.Clock.Left[i] = int64(max(op.N, 1)) * 60000
				}
				o.Clock.Running = -1
			} else {
				o.Clock.run(op.N, len(t.Seats))
			}
			changed = append(changed, o.ID)
		}
	case "take": // a piece out of a bag, at x, y
		bag, err := get(op.ID)
		if err != nil || bag.Kind != "bag" || bag.Holds == nil {
			return nil, nil, "", errors.New("that isn't a bag")
		}
		if bag.Left == 0 {
			return nil, nil, "", errors.New(deckName(bag) + " is empty")
		}
		if bag.Left > 0 {
			bag.Left--
		}
		p := *bag.Holds
		p.X, p.Y = clampXY(op.X, op.Y)
		changed = append(changed, t.add(&p).ID, bag.ID)
	case "tobag": // pieces back into a bag
		bag, err := get(op.To)
		if err != nil || bag.Kind != "bag" {
			return nil, nil, "", errors.New("that isn't a bag")
		}
		for _, id := range ids {
			if o, err := get(id); err == nil && o.Kind == "piece" {
				delete(t.Objs, id)
				removed = append(removed, id)
				if bag.Left >= 0 {
					bag.Left++
				}
			}
		}
		changed = append(changed, bag.ID)
	case "swap": // two things trade places, unseen (face-down cards stay face down)
		if len(ids) != 2 {
			return nil, nil, "", errors.New("pick two to swap")
		}
		a, err := get(ids[0])
		if err != nil {
			return nil, nil, "", err
		}
		b, err := get(ids[1])
		if err != nil {
			return nil, nil, "", err
		}
		if a.Owner != 0 || b.Owner != 0 || a.Locked || b.Locked {
			return nil, nil, "", errors.New("only things on the table that aren't locked swap")
		}
		a.X, b.X, a.Y, b.Y, a.R, b.R = b.X, a.X, b.Y, a.Y, b.R, a.R
		return []int64{a.ID, b.ID}, nil, by.Name + " swapped two", nil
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
		case "token", "note", "counter":
			o.Text = trimRunes(op.Text, 200)
		case "scores":
			o.Scores = map[string]int{}
		case "clock": // a chess clock: so many minutes for each seat
			mins := op.N
			if mins <= 0 || mins > 600 {
				mins = 10
			}
			o.Clock = &Clock{Left: make([]int64, max(len(t.Seats), 2)), Running: -1}
			for i := range o.Clock.Left {
				o.Clock.Left[i] = int64(mins) * 60000
			}
		default:
			return nil, nil, "", errors.New("you can add a die, a token, a note, a counter, a score sheet or a clock")
		}
		changed = append(changed, t.add(o).ID)
	case "setup": // a built-in set at x, y (decks with the back colour in Color)
		t.backNext = op.Color
		added, err := t.setup(op.Pack, op.X, op.Y)
		t.backNext = ""
		if err != nil {
			return nil, nil, "", err
		}
		changed = added
		say = by.Name + " set out " + packNames[op.Pack]
		t.suggestSeats(seatsFor[op.Pack]) // its seats, if the table has fewer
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
		t.Games = nil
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
	total := 0
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		o := t.Objs[id]
		v := o.Value
		if o.Text == "0/1" { // a two-sided die marked 0 and 1 (Ur, Senet)
			v--
		}
		total += v
		out += fmt.Sprintf("%d (d%d)", v, o.Sides)
	}
	if len(ids) > 1 {
		out += fmt.Sprintf(": %d in all", total)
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
		jokers := 0
		if pack == "cards-jokers" {
			jokers = 2
		}
		cs := deckOf(allRanks, 1, jokers, backFor(t.backNext))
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
		g, ok := gameSets[pack]
		if !ok {
			return nil, fmt.Errorf("unknown set %q", pack)
		}
		ids = g.set(t, x, y)
	}
	if !slices.Contains(t.Games, pack) {
		t.Games = append(t.Games, pack)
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

// view: an object as a player sees it; the moderator also sees face-down
// cards' faces (marked, so their app shows them as still face down).
func (t *Table) view(o *Obj, viewer int64) (View, bool) {
	v, ok := o.view(viewer)
	if ok && viewer != 0 && viewer == t.Moderator && o.Kind == "card" && v.Face == "" {
		v.Face, v.Seen = o.Face, true
	}
	return v, ok
}

// handFaces: every hand's cards, for the moderator only.
func (t *Table) handFaces() map[string][]string {
	out := map[string][]string{}
	for _, o := range t.Objs {
		if o.Owner != 0 && o.Kind == "card" {
			k := strconv.FormatInt(o.Owner, 10)
			out[k] = append(out[k], o.Face)
		}
	}
	return out
}

// forViewer adds what only the moderator gets to a table message.
func (t *Table) forViewer(viewer int64, m map[string]any) map[string]any {
	if viewer != 0 && viewer == t.Moderator {
		m["mod_hands"] = t.handFaces()
	}
	return m
}

func (t *Table) views(viewer int64) []View {
	out := make([]View, 0, len(t.Objs))
	for _, o := range t.Objs {
		if v, ok := t.view(o, viewer); ok {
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
	if _, err := s.db.Exec(`UPDATE rooms SET has_table = 1 WHERE id IN (SELECT room_id FROM tables)`); err != nil {
		return err
	}
	return s.tablesOffOnce()
}

// tablesOffOnce: tables are something a room has added, not part of every
// room. Once (the owner's decision, 2026-11-29), the tables on the rooms
// there were are taken off and what was on them deleted; tables added later
// are never touched by this.
func (s *Store) tablesOffOnce() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS done_once (name TEXT PRIMARY KEY, at INTEGER NOT NULL)`); err != nil {
		return err
	}
	const name = "tables-off-2026-11-29"
	var n int
	if s.db.QueryRow(`SELECT COUNT(*) FROM done_once WHERE name = ?`, name).Scan(&n) == nil && n > 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var removed int64
	if r, err := tx.Exec(`UPDATE rooms SET has_table = 0 WHERE has_table = 1`); err == nil {
		removed, _ = r.RowsAffected()
	} else {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tables`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO done_once (name, at) VALUES (?, ?)`, name, time.Now().Unix()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if removed > 0 {
		log.Printf("tables: took the tables off %d rooms (rooms get a table only when one is added)", removed)
	}
	return nil
}

func (s *Store) hasTable(room int64) bool {
	var n int
	_ = s.db.QueryRow(`SELECT has_table FROM rooms WHERE id = ?`, room).Scan(&n)
	return n == 1 && s.hasModule("table")
}

// tableAddRemove puts a table in a room, or takes it away (and what was on
// it: putting one back gives a fresh table). The room's owner, the server's
// owner and admins only.
func (h *Hub) tableAddRemove(c *client, in inMsg) {
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	room := in.RoomID
	if !h.store.hasModule("table") {
		fail(errors.New("this server doesn't have the table on: its owner can (the server's settings, Modules)"))
		return
	}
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
	// A very big table keeps fewer moves to undo, so saving stays quick.
	for len(b) > 4<<20 && len(t.Undo)+len(t.Redo) > 0 {
		if len(t.Redo) > 0 {
			t.Redo = t.Redo[1:]
		} else {
			t.Undo = t.Undo[1:]
		}
		if b, err = json.Marshal(t); err != nil {
			return err
		}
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
		t.chipsSeen = h.chipsView(t)
		c.send <- encode(t.forViewer(m.ID, withState(t, map[string]any{"type": "table", "room_id": room, "objs": t.views(m.ID), "hands": t.hands(), "players": h.players(room)})))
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
		case "peek": // look at a face-down card on the table, only you (DESIGN.md 12.9)
			o := t.Objs[op.ID]
			if o == nil || o.Kind != "card" || o.Owner != 0 || o.Up {
				fail(errors.New("only a face-down card on the table can be looked at"))
				return
			}
			c.send <- encode(map[string]any{"type": "table-peek", "room_id": room, "id": o.ID, "face": o.Face})
			// Everyone sees that someone looked, as at a real table.
			h.tableUpdate(room, t, []int64{o.ID}, nil, m.Name+" looked at a card", "peek", m.ID)
			return
		case "moderator": // someone runs the game without playing, seeing everything (DESIGN.md 12.9)
			to := op.To
			if !op.On {
				to = 0
			} else if to == 0 {
				to = m.ID
			}
			if !runs && !(to == m.ID && t.Moderator == 0) && !(to == 0 && t.Moderator == m.ID) {
				fail(errors.New("only whoever runs the table picks someone else as moderator, or replaces one"))
				return
			}
			t.Moderator = to
			say := m.Name + " stopped moderating"
			if to != 0 {
				name := m.Name
				if mm, ok := h.store.ByID(to); ok {
					name = mm.Name
				}
				say = name + " is the moderator: they see every card, face down or in a hand"
			}
			h.tableAll(room, t, say)
			h.tableDirty(room)
			return
		case "nudge": // remind the player whose turn it is
			who := t.whoseTurn()
			if who == 0 || who == m.ID {
				return
			}
			msg := encode(map[string]any{"type": "table-nudge", "room_id": room, "by": m.ID})
			for o := range h.tb.at[room] {
				if o.who().ID == who {
					select {
					case o.send <- msg:
					default:
					}
				}
			}
			return
		}
		if seatOps[op.Op] {
			name := func(id int64) string {
				if mm, ok := h.store.ByID(id); ok {
					return mm.Name
				}
				return "?"
			}
			say, err := t.seatOp(m, op, runs, name)
			if err != nil {
				fail(err)
				return
			}
			var clocks []int64
			if op.Op == "turn-end" || op.Op == "turn-set" {
				clocks = t.clocksFollow()
			}
			h.tableUpdate(room, t, clocks, nil, say, op.Op, m.ID)
			h.tableDirty(room)
			return
		}
		if chipOps[op.Op] {
			say, err := h.chipsOp(t, m, op, runs)
			if err != nil {
				fail(err)
				return
			}
			h.tableUpdate(room, t, nil, nil, say, op.Op, m.ID)
			h.tableDirty(room)
			return
		}
		if err := t.mayMove(m, runs); err != nil {
			fail(err)
			return
		}
		switch op.Op {
		case "undo", "redo":
			undo := t.undoLast
			if op.Op == "redo" {
				undo = t.redoLast
			}
			say, err := undo(m)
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
		h.tableUpdate(room, t, changed, removed, say, op.Op, m.ID)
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
	t.chipsSeen = h.chipsView(t)
	hands := t.hands()
	for c := range h.tb.at[room] {
		msg := encode(t.forViewer(c.who().ID, withState(t, map[string]any{"type": "table", "room_id": room, "objs": t.views(c.who().ID), "hands": hands, "players": h.players(room), "say": say, "keep": true})))
		select {
		case c.send <- msg:
		default:
		}
	}
}

// tableUpdate sends everyone at the table what changed, as they may see it.
func (h *Hub) tableUpdate(room int64, t *Table, changed, removed []int64, say, op string, by int64) {
	t.chipsSeen = h.chipsView(t)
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
			if v, ok := t.view(o, viewer); ok {
				views = append(views, v)
			} else {
				gone = append(gone, id) // went into someone else's hand
			}
		}
		msg := encode(t.forViewer(viewer, withState(t, map[string]any{"type": "table-update", "room_id": room, "objs": views, "removed": gone, "hands": hands, "say": say, "op": op, "by": by})))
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
