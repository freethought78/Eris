package main

// The built-in board games (DESIGN.md 14): each sets out its board, pieces,
// dice and bags, and suggests how many seats. Traditional games only, under
// their traditional names; the rules are the players' (the app shows them in
// the Rules panel).

import (
	"fmt"
	"math"
)

type gameSet struct {
	name  string
	seats int
	set   func(t *Table, x, y float64) []int64
}

var gameSets = map[string]gameSet{}

func init() {
	add := func(key, name string, seats int, set func(t *Table, x, y float64) []int64) {
		gameSets[key] = gameSet{name, seats, set}
	}
	add("go9", "Go (9x9)", 2, func(t *Table, x, y float64) []int64 { return goSet(t, x, y, 9) })
	add("go13", "Go (13x13)", 2, func(t *Table, x, y float64) []int64 { return goSet(t, x, y, 13) })
	add("go19", "Go (19x19)", 2, func(t *Table, x, y float64) []int64 { return goSet(t, x, y, 19) })
	add("gomoku", "Gomoku", 2, gomokuSet)
	add("reversi", "Reversi", 2, reversiSet)
	add("backgammon", "Backgammon", 2, backgammonSet)
	add("morris9", "Nine Men's Morris", 2, func(t *Table, x, y float64) []int64 { return morrisSet(t, x, y, 9) })
	add("morris12", "Twelve Men's Morris", 2, func(t *Table, x, y float64) []int64 { return morrisSet(t, x, y, 12) })
	add("mancala", "Mancala (Oware)", 2, mancalaSet)
	add("chinese-checkers", "Chinese Checkers", 2, func(t *Table, x, y float64) []int64 { return chineseCheckersSet(t, x, y, 2) })
	add("chinese-checkers-6", "Chinese Checkers (up to 6)", 6, func(t *Table, x, y float64) []int64 { return chineseCheckersSet(t, x, y, 6) })
	add("ludo", "Ludo", 4, ludoSet)
	add("snakes", "Snakes and Ladders", 4, snakesSet)
	add("shogi", "Shogi", 2, shogiSet)
	add("xiangqi", "Xiangqi", 2, xiangqiSet)
	add("hnefatafl", "Hnefatafl", 2, func(t *Table, x, y float64) []int64 { return taflSet(t, x, y, 11) })
	add("tablut", "Tablut", 2, func(t *Table, x, y float64) []int64 { return taflSet(t, x, y, 9) })
	add("four", "Four in a Row", 2, fourSet)
	add("tictactoe", "Tic-tac-toe", 2, tictactoeSet)
	add("draughts", "International Draughts", 2, func(t *Table, x, y float64) []int64 { return draughtsSet(t, x, y, 10, "international") })
	add("draughts-russian", "Russian Draughts", 2, func(t *Table, x, y float64) []int64 { return draughtsSet(t, x, y, 8, "russian") })
	add("draughts-italian", "Italian Draughts", 2, func(t *Table, x, y float64) []int64 { return draughtsSet(t, x, y, 8, "italian") })
	add("draughts-turkish", "Turkish Draughts", 2, func(t *Table, x, y float64) []int64 { return draughtsSet(t, x, y, 8, "turkish") })
	for k, g := range gameSets {
		packNames[k] = g.name
		seatsFor[k] = g.seats
	}
}

const (
	stoneBlack = "#1b1b1b"
	stoneWhite = "#f2f2f2"
	wood       = "#e8c27a"
)

// boardAt puts a board in place, locked.
func (t *Table) boardAt(x, y float64, b *BoardSpec, look string) *Obj {
	return t.add(&Obj{Kind: "board", X: x, Y: y, Board: b, Text: look, Locked: true})
}

func (t *Table) pieceAt(x, y float64, color, text, ink string, size, r float64) int64 {
	return t.add(&Obj{Kind: "piece", X: x, Y: y, Color: color, Text: text, Ink: ink, Size: size, R: r}).ID
}

// bagAt: a bag giving out a piece (left: how many; -1, as many as you like).
func (t *Table) bagAt(x, y float64, name string, holds Obj, left int) int64 {
	holds.Kind = "piece"
	return t.add(&Obj{Kind: "bag", X: x, Y: y, Text: name, Holds: &holds, Left: left, Locked: true}).ID
}

func (t *Table) dieAt(x, y float64, sides int, text string) int64 {
	o := &Obj{Kind: "die", X: x, Y: y, Sides: sides, Color: "#f5f5f5", Text: text}
	o.Value = 1 + rnd(sides)
	return t.add(o).ID
}

func goSet(t *Table, x, y float64, n int) []int64 {
	b, gap := goBoard(n)
	r := gap * 0.47
	ids := []int64{t.boardAt(x, y, b, "go").ID}
	ids = append(ids, t.bagAt(x-b.W/2-70, y, "Black stones", Obj{Color: stoneBlack, Size: r}, -1))
	ids = append(ids, t.bagAt(x+b.W/2+70, y, "White stones", Obj{Color: stoneWhite, Size: r}, -1))
	return ids
}

func gomokuSet(t *Table, x, y float64) []int64 {
	b := points(15, 15, 34, "#dcb35c", "#3b2a14")
	ids := []int64{t.boardAt(x, y, b, "gomoku").ID}
	ids = append(ids, t.bagAt(x-b.W/2-70, y, "Black stones", Obj{Color: stoneBlack, Size: 16}, -1))
	ids = append(ids, t.bagAt(x+b.W/2+70, y, "White stones", Obj{Color: stoneWhite, Size: 16}, -1))
	return ids
}

func reversiSet(t *Table, x, y float64) []int64 {
	const sq = 64.0
	b := squares(8, 8, sq, "#2e7d4f", "", "#1d4d31", nil)
	b.gridLines(8, 8, sq, "#163d27")
	ids := []int64{t.boardAt(x, y, b, "reversi").ID}
	disc := func(c, r int, black bool) {
		px, py := sqAt(8, 8, sq, c, r)
		color, alt := stoneWhite, stoneBlack
		if black {
			color, alt = alt, color
		}
		ids = append(ids, t.add(&Obj{Kind: "piece", X: x + px, Y: y + py, Color: color, Alt: alt, Size: 26}).ID)
	}
	disc(3, 3, false)
	disc(4, 4, false)
	disc(4, 3, true)
	disc(3, 4, true)
	ids = append(ids, t.bagAt(x+b.W/2+70, y, "Discs (black up; flip with F)", Obj{Color: stoneBlack, Alt: stoneWhite, Size: 26}, 60))
	return ids
}

func backgammonSet(t *Table, x, y float64) []int64 {
	const pw, ph, bar = 52.0, 220.0, 44.0
	w := 12*pw + bar
	h := 2*ph + 80
	b := &BoardSpec{W: w + 40 + 90, H: h + 40, Fill: "#5a3a1e", Reach: 30}
	left := -w/2 - 45
	b.Cells = append(b.Cells, Cell{X: left, Y: -h / 2, W: 6 * pw, H: h, Color: "#2f6b45"}, Cell{X: left + 6*pw + bar, Y: -h / 2, W: 6 * pw, H: h, Color: "#2f6b45"})
	b.Cells = append(b.Cells, Cell{X: left + 12*pw + bar + 10, Y: -h / 2, W: 70, H: h, Color: "#4a2f17", Text: "off"})
	// pointX: the middle of point p (1-24): 1-12 along the bottom from the
	// right, 13-24 along the top from the left.
	pointX := func(p int) float64 {
		i := 12 - p
		if p > 12 {
			i = p - 13
		}
		xx := left + float64(i)*pw + pw/2
		if i >= 6 {
			xx += bar
		}
		return xx
	}
	slot := func(p, k int) (float64, float64) {
		yy := h/2 - 24 - float64(k)*42
		if p > 12 {
			yy = -h/2 + 24 + float64(k)*42
		}
		return pointX(p), yy
	}
	for p := 1; p <= 24; p++ {
		color := "#e8d3a8"
		if p%2 == 0 {
			color = "#a8332b"
		}
		c := Cell{X: pointX(p) - pw/2, W: pw, H: ph, Color: color}
		if p <= 12 {
			c.Y, c.Shape = h/2-ph, "up"
		} else {
			c.Y, c.Shape = -h/2, "down"
		}
		b.Cells = append(b.Cells, c)
		lx, ly := pointX(p), h/2+12
		if p > 12 {
			ly = -h/2 - 12
		}
		b.Labels = append(b.Labels, Label{X: lx, Y: ly, Size: 11, Text: fmt.Sprint(p), Color: "#e8d3a8"})
		for k := 0; k < 6; k++ {
			sx, sy := slot(p, k)
			b.Snaps = append(b.Snaps, [2]float64{sx, sy})
		}
	}
	barX := left + 6*pw + bar/2
	for k := 0; k < 4; k++ {
		b.Snaps = append(b.Snaps, [2]float64{barX, -40 - float64(k)*42}, [2]float64{barX, 40 + float64(k)*42})
	}
	ids := []int64{t.boardAt(x, y, b, "backgammon").ID}
	place := func(p, n int, color string) {
		for k := 0; k < n; k++ {
			sx, sy := slot(p, k)
			ids = append(ids, t.pieceAt(x+sx, y+sy, color, "", "", 21, 0))
		}
	}
	white, black := "#f2efe6", "#2b2b2b"
	place(24, 2, white)
	place(13, 5, white)
	place(8, 3, white)
	place(6, 5, white)
	place(1, 2, black)
	place(12, 5, black)
	place(17, 3, black)
	place(19, 5, black)
	ids = append(ids, t.dieAt(x-40, y+h/2+60, 6, ""), t.dieAt(x+40, y+h/2+60, 6, ""))
	ids = append(ids, t.pieceAt(x+b.W/2+50, y, "#f5f5f5", "64", "#222", 22, 0)) // the doubling cube
	return ids
}

func morrisSet(t *Table, x, y float64, n int) []int64 {
	b := morrisBoard(n == 12)
	ids := []int64{t.boardAt(x, y, b, "morris").ID}
	for i := 0; i < n; i++ {
		row, col := float64(i/3), float64(i%3)
		ids = append(ids, t.pieceAt(x-b.W/2-150+col*46, y-180+row*46, "#f2efe6", "", "", 19, 0))
		ids = append(ids, t.pieceAt(x+b.W/2+58+col*46, y-180+row*46, "#2b2b2b", "", "", 19, 0))
	}
	return ids
}

func mancalaSet(t *Table, x, y float64) []int64 {
	const pit, gap = 46.0, 104.0
	b := &BoardSpec{W: 6*gap + 2*130, H: 300, Fill: "#8b5a2b", Frame: "#5a3a1e", Reach: pit}
	var pits [][2]float64
	for r := 0; r < 2; r++ {
		for c := 0; c < 6; c++ {
			px, py := -2.5*gap+float64(c)*gap, -62+float64(r)*124
			b.Spots = append(b.Spots, Spot{X: px, Y: py, R: pit, Color: "#5e3a18", Ring: "#3f2610", Count: true})
			pits = append(pits, [2]float64{px, py})
		}
	}
	for _, sx := range []float64{-3*gap - 40, 3*gap + 40} { // the stores
		b.Cells = append(b.Cells, Cell{X: sx - 50, Y: -120, W: 100, H: 240, Color: "#5e3a18", Shape: "round"})
		b.Spots = append(b.Spots, Spot{X: sx, Y: 0, R: 1, Color: "#5e3a18", Count: true})
	}
	ids := []int64{t.boardAt(x, y, b, "mancala").ID}
	colors := []string{"#d9c7a3", "#b7c9a8", "#c9a8a8", "#a8b5c9", "#d6c28f"}
	for i, p := range pits {
		for k := 0; k < 4; k++ {
			a := float64(k)*math.Pi/2 + float64(i)
			ids = append(ids, t.pieceAt(x+p[0]+18*math.Cos(a), y+p[1]+18*math.Sin(a), colors[(i+k)%len(colors)], "", "", 8, 0))
		}
	}
	return ids
}

func chineseCheckersSet(t *Table, x, y float64, players int) []int64 {
	b, corners := starBoard()
	ids := []int64{t.boardAt(x, y, b, "chinese-checkers").ID}
	colors := []string{"#e94560", "#f0a500", "#4ecca3", "#5b7fe0", "#b267e6", "#f5f5f5"}
	use := []int{0, 3}
	if players > 2 {
		use = []int{0, 1, 2, 3, 4, 5}
	}
	for _, c := range use {
		for _, p := range corners[c] {
			ids = append(ids, t.pieceAt(x+p[0], y+p[1], colors[c], "", "", 12, 0))
		}
	}
	return ids
}

func ludoSet(t *Table, x, y float64) []int64 {
	const cell = 40.0
	b := &BoardSpec{W: 15*cell + 24, H: 15*cell + 24, Fill: "#333", Reach: cell * 0.6}
	at := func(c, r int) (float64, float64) { return (float64(c) - 7) * cell, (float64(r) - 7) * cell }
	red, green, yellow, blue := "#e53935", "#43a047", "#fdd835", "#1e88e5"
	b.Cells = append(b.Cells, Cell{X: -7.5 * cell, Y: -7.5 * cell, W: 15 * cell, H: 15 * cell, Color: "#fafafa"})
	yard := func(c0, r0 int, color string) [][2]float64 {
		x0, y0 := at(c0, r0)
		b.Cells = append(b.Cells, Cell{X: x0 - cell/2, Y: y0 - cell/2, W: 6 * cell, H: 6 * cell, Color: color})
		b.Cells = append(b.Cells, Cell{X: x0 + cell/2, Y: y0 + cell/2, W: 4 * cell, H: 4 * cell, Color: "#fafafa", Shape: "round"})
		var homes [][2]float64
		for _, d := range [][2]float64{{1.6, 1.6}, {3.4, 1.6}, {1.6, 3.4}, {3.4, 3.4}} {
			hx, hy := x0-cell/2+d[0]*cell, y0-cell/2+d[1]*cell
			b.Spots = append(b.Spots, Spot{X: hx, Y: hy, R: cell * 0.38, Color: color})
			b.Snaps = append(b.Snaps, [2]float64{hx, hy})
			homes = append(homes, [2]float64{hx, hy})
		}
		return homes
	}
	yards := [][][2]float64{yard(0, 0, red), yard(9, 0, green), yard(9, 9, yellow), yard(0, 9, blue)}
	paint := func(c, r int, color string) {
		cx, cy := at(c, r)
		b.Cells = append(b.Cells, Cell{X: cx - cell/2, Y: cy - cell/2, W: cell, H: cell, Color: color})
	}
	for i := 1; i <= 5; i++ { // the home columns
		paint(i, 7, red)
		paint(7, i, green)
		paint(14-i, 7, yellow)
		paint(7, 14-i, blue)
	}
	paint(1, 6, red) // the starting squares
	paint(8, 1, green)
	paint(13, 8, yellow)
	paint(6, 13, blue)
	paint(6, 6, red)
	paint(8, 6, green)
	paint(8, 8, yellow)
	paint(6, 8, blue)
	paint(7, 7, "#9e9e9e")
	for r := 0; r < 15; r++ { // the track's lines and spots
		for c := 0; c < 15; c++ {
			if (c >= 6 && c <= 8) || (r >= 6 && r <= 8) {
				if c >= 6 && c <= 8 && r >= 6 && r <= 8 {
					continue
				}
				cx, cy := at(c, r)
				b.Lines = append(b.Lines, Line{X1: cx - cell/2, Y1: cy - cell/2, X2: cx + cell/2, Y2: cy - cell/2, W: 1, Color: "#9e9e9e"},
					Line{X1: cx - cell/2, Y1: cy - cell/2, X2: cx - cell/2, Y2: cy + cell/2, W: 1, Color: "#9e9e9e"})
				b.Snaps = append(b.Snaps, [2]float64{cx, cy})
			}
		}
	}
	ids := []int64{t.boardAt(x, y, b, "ludo").ID}
	for i, color := range []string{red, green, yellow, blue} {
		for _, p := range yards[i] {
			ids = append(ids, t.pieceAt(x+p[0], y+p[1], color, "", "", 13, 0))
		}
	}
	ids = append(ids, t.dieAt(x+b.W/2+60, y, 6, ""))
	return ids
}

func snakesSet(t *Table, x, y float64) []int64 {
	const cell = 56.0
	b := &BoardSpec{W: 10*cell + 24, H: 10*cell + 24, Fill: "#5a3a1e", Reach: cell * 0.6}
	center := func(n int) (float64, float64) { // square n (1-100), from the bottom left, back and forth
		r := (n - 1) / 10
		c := (n - 1) % 10
		if r%2 == 1 {
			c = 9 - c
		}
		return (float64(c) - 4.5) * cell, (4.5 - float64(r)) * cell
	}
	for n := 1; n <= 100; n++ {
		cx, cy := center(n)
		color := []string{"#fff3c4", "#c8e6c9", "#bbdefb", "#ffcdd2"}[(n+((n-1)/10))%4]
		b.Cells = append(b.Cells, Cell{X: cx - cell/2, Y: cy - cell/2, W: cell, H: cell, Color: color})
		b.Labels = append(b.Labels, Label{X: cx - cell/2 + 12, Y: cy - cell/2 + 10, Size: 11, Text: fmt.Sprint(n), Color: "#5a4632"})
		b.Snaps = append(b.Snaps, [2]float64{cx, cy})
	}
	ladder := func(from, to int) {
		x1, y1 := center(from)
		x2, y2 := center(to)
		dx, dy := x2-x1, y2-y1
		l := math.Hypot(dx, dy)
		ox, oy := -dy/l*9, dx/l*9
		b.Lines = append(b.Lines, Line{X1: x1 + ox, Y1: y1 + oy, X2: x2 + ox, Y2: y2 + oy, W: 4, Color: "#8d5a2b"}, Line{X1: x1 - ox, Y1: y1 - oy, X2: x2 - ox, Y2: y2 - oy, W: 4, Color: "#8d5a2b"})
		for k := 1; k < int(l/24); k++ {
			f := float64(k) * 24 / l
			b.Lines = append(b.Lines, Line{X1: x1 + dx*f + ox, Y1: y1 + dy*f + oy, X2: x1 + dx*f - ox, Y2: y1 + dy*f - oy, W: 3, Color: "#8d5a2b"})
		}
	}
	snake := func(from, to int) {
		x1, y1 := center(from)
		x2, y2 := center(to)
		dx, dy := x2-x1, y2-y1
		l := math.Hypot(dx, dy)
		nx, ny := -dy/l, dx/l
		const parts = 8
		px, py := x1, y1
		for k := 1; k <= parts; k++ {
			f := float64(k) / parts
			w := math.Sin(f*math.Pi*3) * 16 * (1 - f*0.5)
			qx, qy := x1+dx*f+nx*w, y1+dy*f+ny*w
			b.Lines = append(b.Lines, Line{X1: px, Y1: py, X2: qx, Y2: qy, W: 9 - float64(k)*0.6, Color: "#2e7d32"})
			px, py = qx, qy
		}
		b.Spots = append(b.Spots, Spot{X: x1, Y: y1, R: 9, Color: "#1b5e20"})
	}
	for _, l := range [][2]int{{3, 22}, {8, 30}, {28, 55}, {36, 57}, {58, 77}, {75, 86}, {80, 99}} {
		ladder(l[0], l[1])
	}
	for _, s := range [][2]int{{17, 4}, {43, 21}, {54, 34}, {62, 18}, {88, 52}, {95, 76}, {97, 65}} {
		snake(s[0], s[1])
	}
	ids := []int64{t.boardAt(x, y, b, "snakes").ID}
	for i, color := range []string{"#e53935", "#43a047", "#fdd835", "#1e88e5"} {
		ids = append(ids, t.pieceAt(x-b.W/2+30+float64(i)*36, y+b.H/2+40, color, "", "", 14, 0))
	}
	ids = append(ids, t.dieAt(x+b.W/2+60, y, 6, ""))
	return ids
}

func shogiSet(t *Table, x, y float64) []int64 {
	const sq = 60.0
	b := squares(9, 9, sq, wood, "", "#7a5328", nil)
	b.gridLines(9, 9, sq, "#3b2a14")
	ids := []int64{t.boardAt(x, y, b, "shogi").ID}
	back := []string{"香", "桂", "銀", "金", "", "金", "銀", "桂", "香"}
	put := func(c, r int, text string, theirs bool) {
		px, py := sqAt(9, 9, sq, c, r)
		rot := 0.0
		if theirs {
			rot = 180
		}
		ids = append(ids, t.pieceAt(x+px, y+py, "#f3dca6", text, "#2b1d0e", 25, rot))
	}
	for c := 0; c < 9; c++ {
		k := back[c]
		if c == 4 {
			put(c, 8, "王", false)
			put(c, 0, "玉", true)
		} else {
			put(c, 8, k, false)
			put(c, 0, k, true)
		}
		put(c, 6, "歩", false)
		put(c, 2, "歩", true)
	}
	put(1, 7, "角", false)
	put(7, 7, "飛", false)
	put(7, 1, "角", true)
	put(1, 1, "飛", true)
	return ids
}

func xiangqiSet(t *Table, x, y float64) []int64 {
	b, gap := xiangqiBoard()
	ids := []int64{t.boardAt(x, y, b, "xiangqi").ID}
	put := func(c, r int, text, ink string) {
		px, py := ptAt(9, 10, gap, c, r)
		ids = append(ids, t.pieceAt(x+px, y+py, "#f6e7c1", text, ink, 24, 0))
	}
	red, black := "#c62828", "#1b1b1b"
	for c, s := range []string{"俥", "傌", "相", "仕", "帥", "仕", "相", "傌", "俥"} {
		put(c, 9, s, red)
	}
	for c, s := range []string{"車", "馬", "象", "士", "將", "士", "象", "馬", "車"} {
		put(c, 0, s, black)
	}
	put(1, 7, "炮", red)
	put(7, 7, "炮", red)
	put(1, 2, "砲", black)
	put(7, 2, "砲", black)
	for _, c := range []int{0, 2, 4, 6, 8} {
		put(c, 6, "兵", red)
		put(c, 3, "卒", black)
	}
	return ids
}

func taflSet(t *Table, x, y float64, n int) []int64 {
	sq := 52.0
	if n == 9 {
		sq = 60
	}
	mid := n / 2
	special := func(c, r int) bool {
		return (c == mid && r == mid) || ((c == 0 || c == n-1) && (r == 0 || r == n-1))
	}
	b := squares(n, n, sq, "#d9b77e", "#8b6b3f", "#5a3a1e", special)
	b.gridLines(n, n, sq, "#6b4a28")
	ids := []int64{t.boardAt(x, y, b, "tafl").ID}
	put := func(c, r int, color, text, ink string) {
		px, py := sqAt(n, n, sq, c, r)
		ids = append(ids, t.pieceAt(x+px, y+py, color, text, ink, sq*0.4, 0))
	}
	attacker, defender := "#2b2b2b", "#f2efe6"
	var att, def [][2]int
	if n == 11 { // Copenhagen Hnefatafl
		for i := 3; i <= 7; i++ {
			att = append(att, [2]int{i, 0}, [2]int{i, 10}, [2]int{0, i}, [2]int{10, i})
		}
		att = append(att, [2]int{5, 1}, [2]int{5, 9}, [2]int{1, 5}, [2]int{9, 5})
		def = [][2]int{{5, 3}, {5, 4}, {5, 6}, {5, 7}, {3, 5}, {4, 5}, {6, 5}, {7, 5}, {4, 4}, {6, 4}, {4, 6}, {6, 6}}
	} else { // Tablut
		for i := 3; i <= 5; i++ {
			att = append(att, [2]int{i, 0}, [2]int{i, 8}, [2]int{0, i}, [2]int{8, i})
		}
		att = append(att, [2]int{4, 1}, [2]int{4, 7}, [2]int{1, 4}, [2]int{7, 4})
		def = [][2]int{{4, 2}, {4, 3}, {4, 5}, {4, 6}, {2, 4}, {3, 4}, {5, 4}, {6, 4}}
	}
	for _, p := range att {
		put(p[0], p[1], attacker, "", "")
	}
	for _, p := range def {
		put(p[0], p[1], defender, "", "")
	}
	put(mid, mid, defender, "♚", "#5a3a1e")
	return ids
}

func fourSet(t *Table, x, y float64) []int64 {
	const gap = 62.0
	b := &BoardSpec{W: 7*gap + 30, H: 6*gap + 30, Fill: "#1e4fb3", Frame: "#163b86", Reach: gap * 0.5}
	for r := 0; r < 6; r++ {
		for c := 0; c < 7; c++ {
			px, py := (float64(c)-3)*gap, (float64(r)-2.5)*gap
			b.Spots = append(b.Spots, Spot{X: px, Y: py, R: 25, Color: "#e8eef9"})
			b.Snaps = append(b.Snaps, [2]float64{px, py})
		}
	}
	ids := []int64{t.boardAt(x, y, b, "four").ID}
	ids = append(ids, t.bagAt(x-b.W/2-70, y, "Red", Obj{Color: "#e53935", Size: 24}, 21))
	ids = append(ids, t.bagAt(x+b.W/2+70, y, "Yellow", Obj{Color: "#fdd835", Size: 24}, 21))
	return ids
}

func tictactoeSet(t *Table, x, y float64) []int64 {
	const sq = 110.0
	b := squares(3, 3, sq, "#fafafa", "", "#fafafa", nil)
	for _, k := range []float64{-0.5, 0.5} {
		b.Lines = append(b.Lines, Line{X1: k * sq, Y1: -1.5 * sq, X2: k * sq, Y2: 1.5 * sq, W: 5, Color: "#424242"},
			Line{X1: -1.5 * sq, Y1: k * sq, X2: 1.5 * sq, Y2: k * sq, W: 5, Color: "#424242"})
	}
	ids := []int64{t.boardAt(x, y, b, "tictactoe").ID}
	ids = append(ids, t.bagAt(x-b.W/2-70, y, "X", Obj{Color: "#ffffff", Text: "✕", Ink: "#d32f2f", Size: 40}, -1))
	ids = append(ids, t.bagAt(x+b.W/2+70, y, "O", Obj{Color: "#ffffff", Text: "◯", Ink: "#1565c0", Size: 40}, -1))
	return ids
}

func draughtsSet(t *Table, x, y float64, n int, kind string) []int64 {
	sq := 56.0
	if n == 8 {
		sq = 64
	}
	dark := func(c, r int) bool { return (c+r)%2 == 1 }
	if kind == "italian" {
		dark = func(c, r int) bool { return (c+r)%2 == 0 }
	}
	var b *BoardSpec
	if kind == "turkish" {
		b = squares(n, n, sq, "#e8c27a", "", "#7a5328", nil)
		b.gridLines(n, n, sq, "#7a5328")
	} else {
		b = squares(n, n, sq, "#f0d9b5", "#8b5a2b", "#4a2f17", dark)
	}
	ids := []int64{t.boardAt(x, y, b, "draughts").ID}
	rows := n/2 - 1
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			mine := r >= n-rows
			theirs := r < rows
			if kind == "turkish" { // the second and third rows, every square
				mine, theirs = r == n-2 || r == n-3, r == 1 || r == 2
			} else if !dark(c, r) {
				continue
			}
			px, py := sqAt(n, n, sq, c, r)
			if mine {
				ids = append(ids, t.pieceAt(x+px, y+py, "#f2efe6", "", "", sq*0.4, 0))
			} else if theirs {
				ids = append(ids, t.pieceAt(x+px, y+py, "#2b2b2b", "", "", sq*0.4, 0))
			}
		}
	}
	return ids
}
