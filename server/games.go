package main

// Games step 2 (DESIGN.md 12): boards and pieces, the checkers and chess
// sets, game packs (a file of things to set out, made from a table or by
// hand) and undo.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// --- Boards and pieces ---

// A board is Sides squares a side, each Size across, centred where it is;
// Text is its look ("checkers", "chess"), Color its dark squares. A piece is
// a disc in Color with Text on it (a chess piece's glyph, a crown).

const boardSquare = 64

func (t *Table) board(x, y float64, look, dark string) *Obj {
	return t.add(&Obj{Kind: "board", X: x, Y: y, Sides: 8, Size: boardSquare, Text: look, Color: dark, Locked: true})
}

// square is where a board's square (col, row) is, from its top left.
func square(b *Obj, col, row int) (float64, float64) {
	half := float64(b.Sides) * b.Size / 2
	return b.X - half + b.Size*(float64(col)+0.5), b.Y - half + b.Size*(float64(row)+0.5)
}

const (
	lightPiece = "#f2efe6"
	darkPiece  = "#2b2b2b"
	redPiece   = "#c0392b"
)

func (t *Table) checkers(x, y float64) []int64 {
	b := t.board(x, y, "checkers", "#8b5a2b")
	ids := []int64{b.ID}
	for row := 0; row < 8; row++ {
		if row == 3 || row == 4 {
			continue
		}
		color := darkPiece
		if row > 4 {
			color = redPiece
		}
		for col := 0; col < 8; col++ {
			if (col+row)%2 == 1 {
				px, py := square(b, col, row)
				ids = append(ids, t.add(&Obj{Kind: "piece", X: px, Y: py, Color: color}).ID)
			}
		}
	}
	return ids
}

func (t *Table) chess(x, y float64) []int64 {
	b := t.board(x, y, "chess", "#769656")
	ids := []int64{b.ID}
	back := []string{"♜", "♞", "♝", "♛", "♚", "♝", "♞", "♜"}
	for col := 0; col < 8; col++ {
		for _, p := range []struct {
			row   int
			glyph string
			color string
		}{{0, back[col], darkPiece}, {1, "♟", darkPiece}, {6, "♟", lightPiece}, {7, back[col], lightPiece}} {
			px, py := square(b, col, p.row)
			ids = append(ids, t.add(&Obj{Kind: "piece", X: px, Y: py, Color: p.color, Text: p.glyph}).ID)
		}
	}
	return ids
}

// --- Game packs ---

// Pack is a game pack: things to set out, placed around where it's put.
// The app loads one from a file (personal packs) and saves the table as
// one. Card faces are the app's own names ("std:AS") or words ("text:...").
type Pack struct {
	Name  string     `json:"name"`
	Items []PackItem `json:"items"`
}

type PackItem struct {
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	R      float64 `json:"r,omitempty"`
	Locked bool    `json:"locked,omitempty"`
	Face   string  `json:"face,omitempty"`
	Back   string  `json:"back,omitempty"`
	Up     bool    `json:"up,omitempty"`
	Cards  []Card  `json:"cards,omitempty"`
	Sides  int     `json:"sides,omitempty"`
	Value  int     `json:"value,omitempty"`
	Size   float64 `json:"size,omitempty"`
	Color  string  `json:"color,omitempty"`
	Text   string  `json:"text,omitempty"`
}

const maxPackItems, maxPackCards = 400, 1000

// cardName keeps a card's side to what the app draws itself (no addresses).
func cardName(s string) string {
	s = trimRunes(strings.TrimSpace(s), 300)
	if s == "" || strings.HasPrefix(s, "std:") || strings.HasPrefix(s, "text:") {
		return s
	}
	return "text:" + s
}

func colorOf(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 40 || strings.ContainsAny(s, ";{}<>\"'") {
		return ""
	}
	return s
}

// setPack lays a pack out around x, y.
func (t *Table) setPack(p Pack, x, y float64) ([]int64, error) {
	if len(p.Items) == 0 {
		return nil, errors.New("that game pack is empty")
	}
	if len(p.Items) > maxPackItems {
		return nil, fmt.Errorf("a game pack has up to %d things", maxPackItems)
	}
	total := 0
	for _, it := range p.Items {
		total += len(it.Cards)
	}
	if total > maxPackCards {
		return nil, fmt.Errorf("a game pack has up to %d cards", maxPackCards)
	}
	var ids []int64
	for _, it := range p.Items {
		o := &Obj{Kind: it.Kind, R: float64((int(it.R)%360 + 360) % 360), Locked: it.Locked, Color: colorOf(it.Color), Text: trimRunes(it.Text, 200)}
		o.X, o.Y = clampXY(x+it.X, y+it.Y)
		switch it.Kind {
		case "card":
			o.Card = Card{Face: cardName(it.Face), Back: cardName(it.Back)}
			if o.Back == "" {
				o.Back = "std:back:1"
			}
			o.Up = it.Up
		case "deck":
			for _, c := range it.Cards {
				c = Card{Face: cardName(c.Face), Back: cardName(c.Back)}
				if c.Back == "" {
					c.Back = "std:back:1"
				}
				o.Cards = append(o.Cards, c)
			}
		case "die":
			o.Sides = it.Sides
			if o.Sides < 2 || o.Sides > 100 {
				o.Sides = 6
			}
			o.Value = it.Value
			if o.Value < 1 || o.Value > o.Sides {
				o.Value = 1 + rnd(o.Sides)
			}
		case "board":
			o.Sides = min(max(it.Sides, 2), 20)
			o.Size = min(max(it.Size, 20), 200)
		case "token", "note", "piece":
		default:
			continue // something this version doesn't know
		}
		ids = append(ids, t.add(o).ID)
	}
	if len(ids) == 0 {
		return nil, errors.New("nothing in that game pack is something Eris knows")
	}
	return ids, nil
}

// export is the table as a pack (not what's in hands), around its middle.
func (t *Table) export(name string) Pack {
	p := Pack{Name: name, Items: []PackItem{}}
	var x0, y0, x1, y1 float64
	first := true
	for _, o := range t.Objs {
		if o.Owner != 0 {
			continue
		}
		if first {
			x0, y0, x1, y1, first = o.X, o.Y, o.X, o.Y, false
		}
		x0, y0, x1, y1 = min(x0, o.X), min(y0, o.Y), max(x1, o.X), max(y1, o.Y)
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	for _, o := range t.sorted() {
		if o.Owner != 0 {
			continue
		}
		p.Items = append(p.Items, PackItem{Kind: o.Kind, X: o.X - cx, Y: o.Y - cy, R: o.R, Locked: o.Locked, Face: o.Face, Back: o.Back, Up: o.Up,
			Cards: o.Cards, Sides: o.Sides, Value: o.Value, Size: o.Size, Color: o.Color, Text: o.Text})
	}
	return p
}

// sorted: the table's things, bottom first.
func (t *Table) sorted() []*Obj {
	out := make([]*Obj, 0, len(t.Objs))
	for _, o := range t.Objs {
		out = append(out, o)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Z < out[j-1].Z; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// --- Undo ---

// A snapshot is the table before a move, kept (not saved) so the move can
// be undone; the last 30 are kept. A drag is one move however many steps it
// sends.
type snapshot struct {
	objs   []byte
	nextID int64
	nextZ  int64
	by     int64
	name   string
	what   string
	ids    string
	at     time.Time
}

const undoKeep = 30

var undoNames = map[string]string{"move": "move", "flip": "flip", "rotate": "turn", "lock": "lock", "delete": "delete", "roll": "roll",
	"set": "change", "shuffle": "shuffle", "draw": "draw", "deal": "deal", "todeck": "card onto a deck", "stack": "stack",
	"hand": "card into their hand", "play": "card played", "gather": "gather", "add": "addition", "setup": "set out", "pack": "game pack",
	"clear": "reset"}

// snap notes the table before op, unless it's the same drag as the last
// one; it says whether it noted it.
func (t *Table) snap(by Member, op Op) bool {
	ids := fmt.Sprint(op.IDs, op.ID)
	if n := len(t.undo); n > 0 && op.Op == "move" {
		last := t.undo[n-1]
		if last.what == "move" && last.by == by.ID && last.ids == ids && time.Since(last.at) < 3*time.Second && !op.On {
			t.undo[n-1].at = time.Now()
			return false
		}
	}
	b, err := json.Marshal(t.Objs)
	if err != nil {
		return false
	}
	t.undo = append(t.undo, snapshot{objs: b, nextID: t.NextID, nextZ: t.NextZ, by: by.ID, name: by.Name, what: op.Op, ids: ids, at: time.Now()})
	if len(t.undo) > undoKeep {
		t.undo = t.undo[len(t.undo)-undoKeep:]
	}
	return true
}

// unsnap forgets the last snapshot (the move failed, or changed nothing).
func (t *Table) unsnap() {
	if n := len(t.undo); n > 0 {
		t.undo = t.undo[:n-1]
	}
}

// undoLast puts the table back as it was before the last move. It says what
// was undone.
func (t *Table) undoLast(by Member) (string, error) {
	n := len(t.undo)
	if n == 0 {
		return "", errors.New("nothing to undo")
	}
	s := t.undo[n-1]
	objs := map[int64]*Obj{}
	if err := json.Unmarshal(s.objs, &objs); err != nil {
		return "", err
	}
	t.undo = t.undo[:n-1]
	t.Objs, t.NextID, t.NextZ = objs, s.nextID, max(t.NextZ, s.nextZ)
	whose := s.name + "'s"
	if s.by == by.ID {
		whose = "their"
	}
	return fmt.Sprintf("%s undid %s %s", by.Name, whose, undoNames[s.what]), nil
}
