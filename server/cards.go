package main

// Cards and tiles (DESIGN.md 14): decks with backs of different colours,
// combined into one and sorted back out; the smaller and double decks some
// card games need; dominoes and Mahjong tiles, which work like cards (drawn
// from the boneyard or the wall into your rack, which only you see).

import "fmt"

var backColors = map[string]bool{"blue": true, "red": true, "green": true, "purple": true, "black": true}

// backFor: a deck back's name ("std:back:red"); the first decks' back is "std:back:1" (blue).
func backFor(color string) string {
	if backColors[color] && color != "blue" {
		return "std:back:" + color
	}
	return "std:back:1"
}

// deckOf: copies of a deck of the given ranks in four suits, plus jokers.
func deckOf(ranks []string, copies, jokers int, back string) []Card {
	var cs []Card
	for k := 0; k < copies; k++ {
		for _, s := range []string{"S", "H", "D", "C"} {
			for _, r := range ranks {
				cs = append(cs, Card{Face: "std:" + r + s, Back: back})
			}
		}
	}
	for j := 0; j < jokers; j++ {
		cs = append(cs, Card{Face: fmt.Sprintf("std:JK%d", j%2+1), Back: back})
	}
	shuffleCards(cs)
	return cs
}

var allRanks = []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}

func init() {
	deck := func(key, name string, seats int, ranks []string, copies, jokers int) {
		gameSets[key] = gameSet{name, seats, func(t *Table, x, y float64) []int64 {
			return []int64{t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: deckOf(ranks, copies, jokers, backFor(t.backNext)), Text: name}).ID}
		}}
	}
	deck("cards-euchre", "a Euchre deck (9 to ace)", 4, []string{"9", "10", "J", "Q", "K", "A"}, 1, 0)
	deck("cards-piquet", "a 32-card deck (7 to ace)", 2, []string{"7", "8", "9", "10", "J", "Q", "K", "A"}, 1, 0)
	deck("pinochle", "a Pinochle deck (two of 9 to ace)", 4, []string{"9", "10", "J", "Q", "K", "A"}, 2, 0)
	deck("canasta", "a Canasta deck (two decks and four jokers)", 4, allRanks, 2, 4)
	gameSets["dominoes6"] = gameSet{"Dominoes (double six)", 4, func(t *Table, x, y float64) []int64 { return dominoesSet(t, x, y, 6) }}
	gameSets["dominoes9"] = gameSet{"Dominoes (double nine)", 4, func(t *Table, x, y float64) []int64 { return dominoesSet(t, x, y, 9) }}
	gameSets["mahjong"] = gameSet{"Mahjong", 4, mahjongSet}
	gameSets["poker"] = gameSet{"Poker", 6, pokerSet}
	for _, k := range []string{"cards-euchre", "cards-piquet", "pinochle", "canasta", "dominoes6", "dominoes9", "mahjong", "poker"} {
		packNames[k] = gameSets[k].name
		seatsFor[k] = gameSets[k].seats
	}
}

func dominoesSet(t *Table, x, y float64, top int) []int64 {
	var cs []Card
	for a := 0; a <= top; a++ {
		for b := a; b <= top; b++ {
			cs = append(cs, Card{Face: fmt.Sprintf("dom:%d-%d", a, b), Back: "dom:back"})
		}
	}
	shuffleCards(cs)
	return []int64{t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: cs, Text: "the boneyard"}).ID}
}

// mahjongSet: the 144 tiles shuffled into the wall (a deck to draw from).
func mahjongSet(t *Table, x, y float64) []int64 {
	var cs []Card
	tile := func(f string) { cs = append(cs, Card{Face: "mj:" + f, Back: "mj:back"}) }
	for k := 0; k < 4; k++ {
		for n := 1; n <= 9; n++ {
			tile(fmt.Sprintf("m%d", n)) // characters
			tile(fmt.Sprintf("s%d", n)) // bamboo
			tile(fmt.Sprintf("p%d", n)) // circles
		}
		for _, w := range []string{"wE", "wS", "wW", "wN", "dR", "dG", "dW"} { // winds, dragons
			tile(w)
		}
	}
	for n := 1; n <= 4; n++ {
		tile(fmt.Sprintf("f%d", n)) // flowers
		tile(fmt.Sprintf("t%d", n)) // seasons
	}
	shuffleCards(cs)
	ids := []int64{t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: cs, Text: "the wall"}).ID}
	ids = append(ids, t.dieAt(x-150, y, 6, ""), t.dieAt(x-90, y, 6, ""), t.dieAt(x-210, y, 6, ""))
	ids = append(ids, t.pieceAt(x+150, y, "#fafafa", "東", "#c62828", 22, 0)) // the round's wind
	return ids
}

// pokerSet: a deck, the dealer button, and chips at the table.
func pokerSet(t *Table, x, y float64) []int64 {
	ids := []int64{t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: deckOf(allRanks, 1, 0, backFor(t.backNext)), Text: "the deck"}).ID}
	ids = append(ids, t.pieceAt(x+130, y, "#fafafa", "D", "#212121", 20, 0))
	if t.Chips == nil {
		t.Chips = &Chips{Mode: "table", Start: 1000}
	}
	return ids
}

// merge puts decks' cards into one (the first), for games with several.
func (t *Table) merge(by Member, ids []int64, to int64) ([]int64, []int64, error) {
	d := t.Objs[to]
	if d == nil || d.Kind != "deck" || (d.Owner != 0 && d.Owner != by.ID) {
		return nil, nil, fmt.Errorf("that isn't a deck")
	}
	var removed []int64
	for _, id := range ids {
		o := t.Objs[id]
		if id == to || o == nil || o.Kind != "deck" || o.Owner != 0 {
			continue
		}
		d.Cards = append(d.Cards, o.Cards...)
		delete(t.Objs, id)
		removed = append(removed, id)
	}
	shuffleCards(d.Cards)
	return []int64{d.ID}, removed, nil
}

// splitBacks sorts a deck's cards back out by their backs, a deck each.
func (t *Table) splitBacks(id int64) ([]int64, error) {
	d := t.Objs[id]
	if d == nil || d.Kind != "deck" {
		return nil, fmt.Errorf("that isn't a deck")
	}
	byBack := map[string][]Card{}
	var order []string
	for _, c := range d.Cards {
		if _, ok := byBack[c.Back]; !ok {
			order = append(order, c.Back)
		}
		byBack[c.Back] = append(byBack[c.Back], c)
	}
	if len(order) < 2 {
		return []int64{d.ID}, nil
	}
	d.Cards = byBack[order[0]]
	changed := []int64{d.ID}
	for i, b := range order[1:] {
		changed = append(changed, t.add(&Obj{Kind: "deck", X: d.X + float64(i+1)*130, Y: d.Y, Cards: byBack[b], Text: d.Text}).ID)
	}
	return changed, nil
}

// The piecepack (public domain): 24 tiles in four suits (Suns, Moons,
// Crowns, Arms) of six values (null, ace, 2-5), 24 coins, 4 pawns and 4
// dice, for the 100+ games written for it.
var ppSuits = []struct{ key, color string }{{"S", "#c62828"}, {"M", "#212121"}, {"C", "#2e7d32"}, {"A", "#1565c0"}}

func piecepackSet(t *Table, x, y float64) []int64 {
	var tiles []Card
	for _, s := range ppSuits {
		for v := 0; v <= 5; v++ {
			tiles = append(tiles, Card{Face: fmt.Sprintf("pp:%s%d", s.key, v), Back: "pp:back"})
		}
	}
	shuffleCards(tiles)
	ids := []int64{t.add(&Obj{Kind: "deck", X: x, Y: y, Cards: tiles, Text: "the tiles"}).ID}
	vals := []string{"·", "A", "2", "3", "4", "5"}
	for i, s := range ppSuits {
		for v := 0; v <= 5; v++ {
			ids = append(ids, t.pieceAt(x+160+float64(v)*40, y-90+float64(i)*44, "#f3e9d2", vals[v], s.color, 17, 0))
		}
		ids = append(ids, t.pieceAt(x+430, y-90+float64(i)*44, s.color, "", "", 15, 0)) // its pawn
		ids = append(ids, t.dieAt(x-160, y-90+float64(i)*60, 6, "pp"+s.key))
	}
	return ids
}

func init() {
	gameSets["piecepack"] = gameSet{"the piecepack", 2, piecepackSet}
	packNames["piecepack"] = "the piecepack"
	seatsFor["piecepack"] = 2
}
