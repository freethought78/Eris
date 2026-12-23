package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestTablePrivacyAndMoves(t *testing.T) {
	s, owner, other := chatStore(t)
	tb := s.loadTable(1)
	players := []int64{owner.ID, other.ID}
	do := func(by Member, op Op) ([]int64, []int64) {
		t.Helper()
		ch, rm, _, err := tb.apply(by, op, players, true)
		if err != nil {
			t.Fatalf("%s: %v", op.Op, err)
		}
		return ch, rm
	}
	ch, _ := do(owner, Op{Op: "setup", Pack: "cards"})
	deck := ch[0]
	if n := len(tb.Objs[deck].Cards); n != 52 {
		t.Fatalf("a deck of %d cards", n)
	}
	// Nobody sees what's in a deck: only how many, and the back.
	for _, v := range tb.views(other.ID) {
		if v.ID == deck && (v.Count != 52 || v.Face != "") {
			t.Fatalf("the deck shows %+v", v)
		}
	}
	b, _ := json.Marshal(tb.views(other.ID))
	if strings.Contains(string(b), "std:AS") && !strings.Contains(string(b), `"count"`) {
		t.Fatal("a card face leaked")
	}

	// Draw 5 to the owner's hand: the owner sees the faces, the other sees nothing.
	do(owner, Op{Op: "draw", ID: deck, N: 5})
	mine, theirs := 0, 0
	for _, v := range tb.views(owner.ID) {
		if v.Hand && v.Face != "" {
			mine++
		}
	}
	for _, v := range tb.views(other.ID) {
		if v.Kind == "card" {
			theirs++
		}
	}
	if mine != 5 || theirs != 0 {
		t.Fatalf("hand: the owner sees %d faces, the other sees %d cards", mine, theirs)
	}
	if tb.hands()[owner.ID] != 5 {
		t.Fatal("hand count")
	}

	// Others can't touch your hand.
	var handCard int64
	for _, o := range tb.Objs {
		if o.Owner == owner.ID {
			handCard = o.ID
		}
	}
	if ch, _, _, _ := tb.apply(other, Op{Op: "play", ID: handCard, X: 0, Y: 0, On: true}, players, true); len(ch) != 0 {
		t.Fatal("someone played a card from another's hand")
	}
	// Played face down: others still don't see its face; flipped: they do.
	do(owner, Op{Op: "play", ID: handCard, X: 100, Y: 100})
	if v, _ := tb.Objs[handCard].view(other.ID); v.Face != "" {
		t.Fatal("a face-down card shows its face")
	}
	do(other, Op{Op: "flip", ID: handCard})
	if v, _ := tb.Objs[handCard].view(other.ID); v.Face == "" {
		t.Fatal("a face-up card hides its face")
	}

	// Deal 3 to each of the two players.
	do(owner, Op{Op: "deal", ID: deck, N: 3})
	if h := tb.hands(); h[owner.ID] != 7 || h[other.ID] != 3 {
		t.Fatalf("after dealing: %v", h)
	}
	// Stack two table cards, then gather everything back.
	c1 := do2(t, tb, owner, Op{Op: "draw", ID: deck, On: true, X: 0, Y: 0}, players)
	c2 := do2(t, tb, owner, Op{Op: "draw", ID: deck, On: true, X: 50, Y: 0}, players)
	ch, rm := do(owner, Op{Op: "stack", IDs: []int64{c1, c2}})
	if len(rm) != 2 || tb.Objs[ch[0]].Kind != "deck" || len(tb.Objs[ch[0]].Cards) != 2 {
		t.Fatal("stacking two cards")
	}
	do(owner, Op{Op: "gather", ID: deck})
	if n := len(tb.Objs[deck].Cards); n != 50 { // 2 are in the new little deck
		t.Fatalf("gathered %d", n)
	}
	if len(tb.hands()) != 0 {
		t.Fatal("hands weren't gathered")
	}

	// Dice: rolled on the server, within their sides.
	ch, _ = do(owner, Op{Op: "add", Kind: "die", Sides: 20})
	for i := 0; i < 50; i++ {
		do(other, Op{Op: "roll", ID: ch[0]})
		if v := tb.Objs[ch[0]].Value; v < 1 || v > 20 {
			t.Fatalf("a d20 rolled %d", v)
		}
	}

	// Kept: saved and loaded back the same.
	if err := s.saveTable(tb); err != nil {
		t.Fatal(err)
	}
	back := s.loadTable(1)
	if len(back.Objs) != len(tb.Objs) || back.NextID != tb.NextID {
		t.Fatal("the table didn't load back the same")
	}
}

func do2(t *testing.T, tb *Table, by Member, op Op, players []int64) int64 {
	t.Helper()
	ch, _, _, err := tb.apply(by, op, players, true)
	if err != nil {
		t.Fatal(err)
	}
	return ch[0]
}

func TestGamesStep2(t *testing.T) {
	s, owner, other := chatStore(t)
	tb := s.loadTable(1)
	players := []int64{owner.ID, other.ID}
	do := func(by Member, op Op) []int64 {
		t.Helper()
		tb.snap(by, op)
		ch, _, _, err := tb.apply(by, op, players, true)
		if err != nil {
			t.Fatal(err)
		}
		return ch
	}
	ids := do(owner, Op{Op: "setup", Pack: "chess"})
	if len(ids) != 33 || tb.Objs[ids[0]].Kind != "board" || !tb.Objs[ids[0]].Locked {
		t.Fatalf("chess: %d things", len(ids))
	}
	if n := len(do(owner, Op{Op: "setup", Pack: "checkers", X: 800})); n != 25 {
		t.Fatalf("checkers: %d things", n)
	}
	// Moving a piece (a drag of several steps) is one move to undo.
	p := ids[1]
	x0 := tb.Objs[p].X
	do(other, Op{Op: "move", IDs: []int64{p}, Pos: []float64{10, 10}, On: true})
	do(other, Op{Op: "move", IDs: []int64{p}, Pos: []float64{20, 20}})
	do(other, Op{Op: "move", IDs: []int64{p}, Pos: []float64{30, 30}})
	say, err := tb.undoLast(owner)
	if err != nil || tb.Objs[p].X != x0 || say != "Owner undid Other's move" {
		t.Fatalf("undo: %q %v x=%v", say, err, tb.Objs[p].X)
	}
	// Undoing a reset brings everything back.
	n := len(tb.Objs)
	do(owner, Op{Op: "clear"})
	if len(tb.Objs) != 0 {
		t.Fatal("not cleared")
	}
	if _, err := tb.undoLast(owner); err != nil || len(tb.Objs) != n {
		t.Fatalf("after undoing the reset: %d of %d", len(tb.Objs), n)
	}
	// Redo makes the reset again; undo once more brings it all back; and it
	// all survives being saved and loaded (the server restarting).
	if say, err := tb.redoLast(other); err != nil || len(tb.Objs) != 0 || say != "Other redid Owner's reset" {
		t.Fatalf("redo: %q %v (%d things)", say, err, len(tb.Objs))
	}
	if _, err := tb.undoLast(owner); err != nil || len(tb.Objs) != n {
		t.Fatal("undo after redo")
	}
	if err := s.saveTable(tb); err != nil {
		t.Fatal(err)
	}
	back := s.loadTable(1)
	if len(back.Undo) != len(tb.Undo) || len(back.Redo) != len(tb.Redo) || len(back.Undo) == 0 {
		t.Fatalf("after loading: %d to undo (was %d), %d to redo (was %d)", len(back.Undo), len(tb.Undo), len(back.Redo), len(tb.Redo))
	}
	if _, err := back.undoLast(owner); err != nil {
		t.Fatalf("undo after a restart: %v", err)
	}
	// A pack, saved and set out again; addresses don't get in as card faces.
	pack := tb.export("both")
	if len(pack.Items) != n {
		t.Fatalf("export: %d of %d", len(pack.Items), n)
	}
	pack.Items = append(pack.Items, PackItem{Kind: "card", Face: "https://example.com/x.png"}, PackItem{Kind: "spaceship"},
		PackItem{Kind: "deck", Cards: []Card{{Face: "text:Go to jail"}}})
	added, err := tb.setPack(pack, 0, 3000)
	if err != nil || len(added) != n+2 {
		t.Fatalf("pack: %d, %v", len(added), err)
	}
	for _, id := range added {
		if o := tb.Objs[id]; o.Kind == "card" && o.Face != "text:https://example.com/x.png" {
			t.Fatalf("a card face from a pack: %q", o.Face)
		}
	}
	for i := 0; i < 40; i++ {
		do(owner, Op{Op: "add", Kind: "token"})
	}
	if len(tb.Undo) != undoKeep {
		t.Fatalf("%d moves kept to undo", len(tb.Undo))
	}
}

func TestTablesOffOnce(t *testing.T) {
	s, owner, _ := chatStore(t)
	// A table added after the one-time clean-up stays, and so does what's on it.
	withTable(t, s)
	h := newHub(s)
	_ = h
	if _, err := s.db.Exec(`UPDATE rooms SET has_table = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	tb := s.loadTable(1)
	tb.apply(owner, Op{Op: "setup", Pack: "chess"}, nil, true)
	s.saveTable(tb)
	if err := s.tablesOffOnce(); err != nil {
		t.Fatal(err)
	}
	if !s.hasTable(1) || len(s.loadTable(1).Objs) == 0 {
		t.Fatal("the clean-up ran again and took a newer table")
	}
}

func TestSeatsAndTurns(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	tb := s.loadTable(1)
	name := func(id int64) string { m, _ := s.ByID(id); return m.Name }
	do := func(m Member, op Op, runs bool) string {
		t.Helper()
		say, err := tb.seatOp(m, op, runs, name)
		if err != nil {
			t.Fatal(err)
		}
		return say
	}
	tb.apply(owner, Op{Op: "setup", Pack: "chess"}, nil, true)
	tb.suggestSeats(seatsFor["chess"])
	if len(tb.Seats) != 2 {
		t.Fatalf("chess suggests %d seats", len(tb.Seats))
	}
	do(other, Op{Op: "sit", N: 1}, false)
	do(third, Op{Op: "sit", N: -1}, false) // the first free one
	if tb.seatOf(other.ID) != 1 || tb.seatOf(third.ID) != 0 {
		t.Fatalf("seats: %+v", tb.Seats)
	}
	do(owner, Op{Op: "sit", N: -1}, false) // a third person: a seat is added
	if len(tb.Seats) != 3 || tb.seatOf(owner.ID) != 2 {
		t.Fatalf("an extra seat: %+v", tb.Seats)
	}
	// Turns: third (seat 0) starts; ending passes to other (seat 1).
	if tb.whoseTurn() != third.ID {
		t.Fatal("seat 0 doesn't start")
	}
	if _, err := tb.seatOp(other, Op{Op: "turn-end"}, false, name); err == nil {
		t.Fatal("ended someone else's turn")
	}
	if say := do(third, Op{Op: "turn-end"}, false); say != "Other's turn" || tb.whoseTurn() != other.ID {
		t.Fatalf("after ending: %q", say)
	}
	// Strict: only the player whose turn it is moves things (and those who run the table).
	do(other, Op{Op: "turns-lock", On: true}, false)
	if tb.mayMove(third, false) == nil || tb.mayMove(other, false) != nil || tb.mayMove(third, true) != nil {
		t.Fatal("strict turns don't hold")
	}
	// Standing up on your turn passes it on.
	do(other, Op{Op: "stand"}, false)
	if tb.whoseTurn() != owner.ID {
		t.Fatalf("after standing up it's %d's turn", tb.whoseTurn())
	}
	// Saved and loaded, it's all still there.
	s.saveTable(tb)
	back := s.loadTable(1)
	if len(back.Seats) != 3 || !back.TurnLock || back.whoseTurn() != owner.ID {
		t.Fatalf("after loading: %+v", back.tableState())
	}
}

func TestBuiltInGames(t *testing.T) {
	s, owner, other := chatStore(t)
	tb := s.loadTable(1)
	for key, g := range gameSets {
		before := len(tb.Objs)
		ids, err := tb.setup(key, 0, 0)
		if err != nil || len(ids) < 1 || len(tb.Objs)-before != len(ids) {
			t.Fatalf("%s: %d things, %v", key, len(ids), err)
		}
		b := tb.Objs[ids[0]]
		if b.Kind == "deck" && len(b.Cards) > 0 && g.seats >= 2 {
			continue // card and tile games: a deck (the wall, the boneyard) and no board
		}
		if b.Kind != "board" || b.Board == nil || (len(b.Board.Snaps) == 0 && key != "mancala") || g.seats < 2 { // Mancala's seeds lie loose in its pits
			t.Fatalf("%s: its board or seats", key)
		}
	}
	if len(tb.Games) != len(gameSets) {
		t.Fatalf("games noted: %d of %d", len(tb.Games), len(gameSets))
	}
	// Bags give pieces (and count them), take them back; discs flip.
	var bag *Obj
	for _, o := range tb.Objs {
		if o.Kind == "bag" && o.Left > 0 {
			bag = o
			break
		}
	}
	left := bag.Left
	ch, _, _, err := tb.apply(other, Op{Op: "take", ID: bag.ID, X: 5, Y: 6}, nil, false)
	if err != nil || bag.Left != left-1 {
		t.Fatal("take", err)
	}
	p := tb.Objs[ch[0]]
	if p.Kind != "piece" || p.X != 5 {
		t.Fatalf("the piece taken: %+v", p)
	}
	if p.Alt != "" {
		c := p.Color
		tb.apply(other, Op{Op: "flip", IDs: []int64{p.ID}}, nil, false)
		if p.Color == c {
			t.Fatal("a two-sided piece didn't flip")
		}
	}
	if _, _, _, err := tb.apply(owner, Op{Op: "tobag", IDs: []int64{p.ID}, To: bag.ID}, nil, false); err != nil || bag.Left != left || tb.Objs[p.ID] != nil {
		t.Fatal("back into the bag", err)
	}
	// Rolling several dice gives the total.
	var dice []int64
	for id, o := range tb.Objs {
		if o.Kind == "die" && len(dice) < 2 {
			dice = append(dice, id)
		}
	}
	_, _, say, _ := tb.apply(owner, Op{Op: "roll", IDs: dice}, nil, false)
	if !strings.Contains(say, "in all") {
		t.Fatalf("no total: %q", say)
	}
}

func TestStarCorners(t *testing.T) {
	b, corners := starBoard()
	if len(b.Snaps) != 121 {
		t.Fatalf("%d holes", len(b.Snaps))
	}
	for i, c := range corners {
		if len(c) != 10 {
			t.Fatalf("corner %d has %d holes", i, len(c))
		}
	}
}

func TestDecksAndTiles(t *testing.T) {
	s, owner, _ := chatStore(t)
	tb := s.loadTable(1)
	sizes := map[string]int{"cards-euchre": 24, "cards-piquet": 32, "pinochle": 48, "canasta": 108, "dominoes6": 28, "dominoes9": 55, "mahjong": 144}
	for k, n := range sizes {
		ids, _ := tb.setup(k, 0, 0)
		if got := len(tb.Objs[ids[0]].Cards); got != n {
			t.Fatalf("%s: %d of %d", k, got, n)
		}
	}
	// Red and blue decks together, then sorted back out by their backs.
	tb.backNext = "red"
	r, _ := tb.setup("cards", 0, 0)
	tb.backNext = ""
	b, _ := tb.setup("cards", 200, 0)
	if _, _, err := tb.merge(owner, []int64{r[0]}, b[0]); err != nil || len(tb.Objs[b[0]].Cards) != 104 || tb.Objs[r[0]] != nil {
		t.Fatal("merge", err)
	}
	ch, err := tb.splitBacks(b[0])
	if err != nil || len(ch) != 2 || len(tb.Objs[ch[0]].Cards) != 52 || len(tb.Objs[ch[1]].Cards) != 52 {
		t.Fatal("split by backs", err)
	}
}

func TestRemoveSeat(t *testing.T) {
	s, owner, other := chatStore(t)
	tb := s.loadTable(1)
	name := func(id int64) string { m, _ := s.ByID(id); return m.Name }
	tb.suggestSeats(3)
	tb.seatOp(owner, Op{Op: "sit", N: 0}, true, name)
	tb.seatOp(other, Op{Op: "sit", N: 2}, false, name)
	tb.Turn = 2
	if _, err := tb.seatOp(other, Op{Op: "seat-remove", N: 1}, false, name); err == nil {
		t.Fatal("a player removed a seat")
	}
	if _, err := tb.seatOp(owner, Op{Op: "seat-remove", N: 1}, true, name); err != nil || len(tb.Seats) != 2 || tb.whoseTurn() != other.ID {
		t.Fatalf("after removing the empty seat: %d seats, turn %d, %v", len(tb.Seats), tb.whoseTurn(), err)
	}
	say, _ := tb.seatOp(owner, Op{Op: "seat-remove", N: 1}, true, name)
	if say != "Owner took away Other's seat" || len(tb.Seats) != 1 || tb.seatOf(other.ID) >= 0 {
		t.Fatalf("removing a taken seat: %q", say)
	}
}

// Hidden-information games (DESIGN.md 12.9): two face-down cards swap places
// unseen; only the moderator sees face-down faces and everyone's hands.
func TestTableSwapAndModerator(t *testing.T) {
	s, owner, other := chatStore(t)
	tb := s.loadTable(1)
	players := []int64{owner.ID, other.ID}
	do := func(by Member, op Op) []int64 {
		t.Helper()
		ch, _, _, err := tb.apply(by, op, players, true)
		if err != nil {
			t.Fatalf("%s: %v", op.Op, err)
		}
		return ch
	}
	deck := do(owner, Op{Op: "setup", Pack: "cards"})[0]
	// One card into the owner's hand, then played face down on the table.
	do(owner, Op{Op: "draw", ID: deck, N: 1})
	for _, o := range tb.Objs {
		if o.Kind == "card" && o.Owner == owner.ID {
			do(owner, Op{Op: "play", ID: o.ID, X: 50, Y: 50})
		}
	}
	var down []*Obj
	for _, o := range tb.Objs {
		if o.Kind == "card" && o.Owner == 0 && !o.Up {
			down = append(down, o)
		}
	}
	if len(down) == 0 {
		t.Fatal("no face-down card on the table")
	}
	c := down[0]
	// A second thing to swap with: a die.
	die := do(owner, Op{Op: "add", Kind: "die", Sides: 6, X: 200, Y: 200})[0]
	cx, cy := c.X, c.Y
	do(other, Op{Op: "swap", IDs: []int64{c.ID, die}})
	if c.X != 200 || c.Y != 200 || tb.Objs[die].X != cx || tb.Objs[die].Y != cy || c.Up {
		t.Fatalf("swap: card at %v,%v up %v", c.X, c.Y, c.Up)
	}
	seen := func(viewer int64) string {
		for _, v := range tb.views(viewer) {
			if v.ID == c.ID {
				return v.Face
			}
		}
		return ""
	}
	if seen(other.ID) != "" || seen(owner.ID) != "" {
		t.Fatal("a face-down card shows its face to players")
	}
	tb.Moderator = other.ID
	if seen(other.ID) != c.Face || seen(owner.ID) != "" {
		t.Fatal("only the moderator sees the face-down card")
	}
	do(owner, Op{Op: "draw", ID: deck, N: 2})
	if h := tb.forViewer(other.ID, map[string]any{})["mod_hands"].(map[string][]string); len(h[strconv.FormatInt(owner.ID, 10)]) == 0 {
		t.Fatal("the moderator doesn't see the hands")
	}
	if _, ok := tb.forViewer(owner.ID, map[string]any{})["mod_hands"]; ok {
		t.Fatal("a player sees the hands")
	}
}
