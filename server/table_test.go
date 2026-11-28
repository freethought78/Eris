package main

import (
	"encoding/json"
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
