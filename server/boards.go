package main

// Boards (DESIGN.md 12.8): a board is described here, once, as what to draw
// (cells, lines, holes and pits, labels) and the spots pieces snap to; the
// app draws any board from that, so every kind of board (squares, lines
// meeting at points, a star of holes, tracks, pits) is one drawing routine,
// and game packs can bring boards of their own the same way.

import "math"

// BoardSpec is a board, centred on its object's position.
type BoardSpec struct {
	W      float64      `json:"w"`
	H      float64      `json:"h"`
	Fill   string       `json:"fill"`
	Frame  string       `json:"frame,omitempty"`
	Cells  []Cell       `json:"cells,omitempty"`
	Lines  []Line       `json:"lines,omitempty"`
	Spots  []Spot       `json:"spots,omitempty"`
	Labels []Label      `json:"labels,omitempty"`
	Snaps  [][2]float64 `json:"snaps,omitempty"`
	Reach  float64      `json:"reach,omitempty"` // how near a spot a piece must be dropped to snap there
	Img    string       `json:"img,omitempty"`   // a picture under it all (game packs: "img:<hash>")
}

// Cell is a filled shape: a rectangle, or a triangle pointing up or down.
type Cell struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Color string  `json:"c"`
	Shape string  `json:"s,omitempty"` // "" rectangle, "up", "down" (triangles), "round"
	Text  string  `json:"t,omitempty"`
}

type Line struct {
	X1    float64 `json:"x1"`
	Y1    float64 `json:"y1"`
	X2    float64 `json:"x2"`
	Y2    float64 `json:"y2"`
	W     float64 `json:"w"`
	Color string  `json:"c"`
}

// Spot is a circle: a hole, a point, a pit; Count shows how many pieces
// lie in it (Mancala's seeds).
type Spot struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	R     float64 `json:"r"`
	Color string  `json:"c"`
	Ring  string  `json:"ring,omitempty"`
	Count bool    `json:"count,omitempty"`
}

type Label struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Size  float64 `json:"size"`
	Text  string  `json:"t"`
	Color string  `json:"c"`
	R     float64 `json:"r,omitempty"` // degrees
}

// squares: cols x rows squares of size sq; dark(c, r) says which are dark.
// It snaps to the squares' middles.
func squares(cols, rows int, sq float64, light, dark, frame string, isDark func(c, r int) bool) *BoardSpec {
	b := &BoardSpec{W: float64(cols)*sq + 28, H: float64(rows)*sq + 28, Fill: frame, Reach: sq * 0.7}
	x0, y0 := -float64(cols)*sq/2, -float64(rows)*sq/2
	b.Cells = append(b.Cells, Cell{X: x0, Y: y0, W: float64(cols) * sq, H: float64(rows) * sq, Color: light})
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if isDark != nil && isDark(c, r) {
				b.Cells = append(b.Cells, Cell{X: x0 + float64(c)*sq, Y: y0 + float64(r)*sq, W: sq, H: sq, Color: dark})
			}
			b.Snaps = append(b.Snaps, [2]float64{x0 + (float64(c)+0.5)*sq, y0 + (float64(r)+0.5)*sq})
		}
	}
	return b
}

// sqAt: the middle of square (c, r) of such a board.
func sqAt(cols, rows int, sq float64, c, r int) (float64, float64) {
	return -float64(cols)*sq/2 + (float64(c)+0.5)*sq, -float64(rows)*sq/2 + (float64(r)+0.5)*sq
}

// gridLines: lines over squares (Shogi, Tafl, Reversi).
func (b *BoardSpec) gridLines(cols, rows int, sq float64, color string) {
	x0, y0 := -float64(cols)*sq/2, -float64(rows)*sq/2
	for c := 0; c <= cols; c++ {
		b.Lines = append(b.Lines, Line{X1: x0 + float64(c)*sq, Y1: y0, X2: x0 + float64(c)*sq, Y2: -y0, W: 1.5, Color: color})
	}
	for r := 0; r <= rows; r++ {
		b.Lines = append(b.Lines, Line{X1: x0, Y1: y0 + float64(r)*sq, X2: -x0, Y2: y0 + float64(r)*sq, W: 1.5, Color: color})
	}
}

// points: lines meeting at cols x rows points, gap apart (Go, Gomoku,
// Xiangqi); it snaps to the points.
func points(cols, rows int, gap float64, fill, line string) *BoardSpec {
	w, h := float64(cols-1)*gap, float64(rows-1)*gap
	b := &BoardSpec{W: w + gap*1.4, H: h + gap*1.4, Fill: fill, Frame: "#5a3d1e", Reach: gap * 0.6}
	for c := 0; c < cols; c++ {
		b.Lines = append(b.Lines, Line{X1: -w/2 + float64(c)*gap, Y1: -h / 2, X2: -w/2 + float64(c)*gap, Y2: h / 2, W: 1.2, Color: line})
	}
	for r := 0; r < rows; r++ {
		b.Lines = append(b.Lines, Line{X1: -w / 2, Y1: -h/2 + float64(r)*gap, X2: w / 2, Y2: -h/2 + float64(r)*gap, W: 1.2, Color: line})
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			b.Snaps = append(b.Snaps, [2]float64{-w/2 + float64(c)*gap, -h/2 + float64(r)*gap})
		}
	}
	return b
}

func ptAt(cols, rows int, gap float64, c, r int) (float64, float64) {
	return -float64(cols-1)*gap/2 + float64(c)*gap, -float64(rows-1)*gap/2 + float64(r)*gap
}

// goBoard: a Go board of n lines, with its star points.
func goBoard(n int) (*BoardSpec, float64) {
	gap := map[int]float64{9: 48, 13: 38, 19: 30}[n]
	b := points(n, n, gap, "#dcb35c", "#3b2a14")
	stars := map[int][]int{9: {2, 6}, 13: {3, 9}, 19: {3, 9, 15}}[n]
	for _, r := range stars {
		for _, c := range stars {
			x, y := ptAt(n, n, gap, c, r)
			b.Spots = append(b.Spots, Spot{X: x, Y: y, R: 3.5, Color: "#3b2a14"})
		}
	}
	if n == 9 || n == 13 {
		x, y := ptAt(n, n, gap, n/2, n/2)
		b.Spots = append(b.Spots, Spot{X: x, Y: y, R: 3.5, Color: "#3b2a14"})
	}
	return b, gap
}

// xiangqiBoard: 9 x 10 points, with the river and the two palaces.
func xiangqiBoard() (*BoardSpec, float64) {
	const gap = 56.0
	b := &BoardSpec{W: 8*gap + 70, H: 9*gap + 70, Fill: "#e9c88b", Frame: "#6b4423", Reach: gap * 0.55}
	w, h := 8*gap, 9*gap
	line := "#5a3417"
	for r := 0; r < 10; r++ {
		y := -h/2 + float64(r)*gap
		b.Lines = append(b.Lines, Line{X1: -w / 2, Y1: y, X2: w / 2, Y2: y, W: 1.4, Color: line})
	}
	for c := 0; c < 9; c++ {
		x := -w/2 + float64(c)*gap
		if c == 0 || c == 8 {
			b.Lines = append(b.Lines, Line{X1: x, Y1: -h / 2, X2: x, Y2: h / 2, W: 1.4, Color: line})
		} else { // the river breaks the inner lines
			b.Lines = append(b.Lines, Line{X1: x, Y1: -h / 2, X2: x, Y2: -h/2 + 4*gap, W: 1.4, Color: line})
			b.Lines = append(b.Lines, Line{X1: x, Y1: -h/2 + 5*gap, X2: x, Y2: h / 2, W: 1.4, Color: line})
		}
	}
	for _, top := range []float64{0, 7} { // the palaces' diagonals
		x1, y1 := ptAt(9, 10, gap, 3, int(top))
		x2, y2 := ptAt(9, 10, gap, 5, int(top)+2)
		b.Lines = append(b.Lines, Line{X1: x1, Y1: y1, X2: x2, Y2: y2, W: 1.2, Color: line}, Line{X1: x2, Y1: y1, X2: x1, Y2: y2, W: 1.2, Color: line})
	}
	b.Labels = append(b.Labels, Label{X: -w / 4, Y: 0, Size: 26, Text: "楚 河", Color: line}, Label{X: w / 4, Y: 0, Size: 26, Text: "漢 界", Color: line})
	for r := 0; r < 10; r++ {
		for c := 0; c < 9; c++ {
			x, y := ptAt(9, 10, gap, c, r)
			b.Snaps = append(b.Snaps, [2]float64{x, y})
		}
	}
	return b, gap
}

// morrisBoard: three squares joined at their middles (Nine and Twelve
// Men's Morris; diagonals for Twelve).
func morrisBoard(diagonals bool) *BoardSpec {
	b := &BoardSpec{W: 560, H: 560, Fill: "#d9b77e", Frame: "#6b4423", Reach: 34}
	line := "#3b2a14"
	for _, s := range []float64{240, 160, 80} {
		pts := [][2]float64{{-s, -s}, {0, -s}, {s, -s}, {s, 0}, {s, s}, {0, s}, {-s, s}, {-s, 0}}
		for i := range pts {
			a, c := pts[i], pts[(i+1)%len(pts)]
			b.Lines = append(b.Lines, Line{X1: a[0], Y1: a[1], X2: c[0], Y2: c[1], W: 3, Color: line})
			b.Spots = append(b.Spots, Spot{X: a[0], Y: a[1], R: 8, Color: line})
			b.Snaps = append(b.Snaps, a)
		}
	}
	for _, d := range [][4]float64{{0, -240, 0, -80}, {240, 0, 80, 0}, {0, 240, 0, 80}, {-240, 0, -80, 0}} {
		b.Lines = append(b.Lines, Line{X1: d[0], Y1: d[1], X2: d[2], Y2: d[3], W: 3, Color: line})
	}
	if diagonals {
		for _, d := range [][4]float64{{-240, -240, -80, -80}, {240, -240, 80, -80}, {240, 240, 80, 80}, {-240, 240, -80, 80}} {
			b.Lines = append(b.Lines, Line{X1: d[0], Y1: d[1], X2: d[2], Y2: d[3], W: 3, Color: line})
		}
	}
	return b
}

// crossBoard: the cross of 33 holes (Fox and Geese with its lines, Peg Solitaire without).
func crossBoard(lines bool) (*BoardSpec, func(c, r int) (float64, float64)) {
	const gap = 64.0
	at := func(c, r int) (float64, float64) { return float64(c-3) * gap, float64(r-3) * gap }
	in := func(c, r int) bool {
		return c >= 0 && r >= 0 && c < 7 && r < 7 && ((c >= 2 && c <= 4) || (r >= 2 && r <= 4))
	}
	b := &BoardSpec{W: 7*gap + 30, H: 7*gap + 30, Fill: "#c8a06a", Frame: "#6b4423", Reach: gap * 0.5}
	for r := 0; r < 7; r++ {
		for c := 0; c < 7; c++ {
			if !in(c, r) {
				continue
			}
			x, y := at(c, r)
			if lines {
				for _, d := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
					if in(c+d[0], r+d[1]) && (d[0] == 0 || d[1] == 0 || (c+r)%2 == 0) {
						x2, y2 := at(c+d[0], r+d[1])
						b.Lines = append(b.Lines, Line{X1: x, Y1: y, X2: x2, Y2: y2, W: 2, Color: "#4a3218"})
					}
				}
			}
			b.Spots = append(b.Spots, Spot{X: x, Y: y, R: 9, Color: "#4a3218"})
			b.Snaps = append(b.Snaps, [2]float64{x, y})
		}
	}
	return b, at
}

// starBoard: Chinese Checkers' star of 121 holes; it gives the holes of each
// of the six corners (top first, going round).
func starBoard() (*BoardSpec, [6][][2]float64) {
	const d = 34.0
	counts := []int{1, 2, 3, 4, 13, 12, 11, 10, 9, 10, 11, 12, 13, 4, 3, 2, 1}
	b := &BoardSpec{W: 13*d + 60, H: 16*d*0.866 + 70, Fill: "#2f5d8a", Frame: "#173450", Reach: d * 0.55}
	var corners [6][][2]float64
	tint := []string{"#e94560", "#f0a500", "#4ecca3", "#5b7fe0", "#b267e6", "#ffffff"}
	for r, n := range counts {
		y := (float64(r) - 8) * d * 0.866
		for i := 0; i < n; i++ {
			x := (float64(i) - float64(n-1)/2) * d
			corner := -1
			switch {
			case r <= 3:
				corner = 0
			case r >= 13:
				corner = 3
			case r <= 7 && i >= n-(8-r)+(r-4)*0+0 && i >= n-(4-(r-4)):
				corner = 1 // top right
			case r <= 7 && i < 4-(r-4):
				corner = 5 // top left
			case r >= 9 && i >= n-(r-8):
				corner = 2 // bottom right
			case r >= 9 && i < r-8:
				corner = 4 // bottom left
			}
			color := "#1c3d5e"
			if corner >= 0 {
				corners[corner] = append(corners[corner], [2]float64{x, y})
				color = blend(tint[corner])
			}
			b.Spots = append(b.Spots, Spot{X: x, Y: y, R: 9, Color: color})
			b.Snaps = append(b.Snaps, [2]float64{x, y})
		}
	}
	return b, corners
}

// blend: a corner's colour, darkened for its holes.
func blend(c string) string {
	return map[string]string{"#e94560": "#7a2a3a", "#f0a500": "#7a5a14", "#4ecca3": "#22705c", "#5b7fe0": "#2c4580", "#b267e6": "#5a3576", "#ffffff": "#8a9aaa"}[c]
}

// circleAt places n things evenly round a circle (used by tracks' pieces).
func circleAt(i, n int, r float64) (float64, float64) {
	a := 2 * math.Pi * float64(i) / float64(n)
	return r * math.Cos(a), r * math.Sin(a)
}
