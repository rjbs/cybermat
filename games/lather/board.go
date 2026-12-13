package lather

import (
	"math"
	"strings"
)

// Bubble colours.  A cell of a Board holds one of these, or Empty.
const (
	Empty = iota
	Orange
	Yellow
	Green
	Blue
	White
	Colors = White // how many colours there are
)

// colorChars writes each colour, by number, in views and tests; '.' is an
// empty cell.
const colorChars = ".oygbw"

// Spot is a cell of a board: a row, counted down from the ceiling, and a
// column across it.
type Spot struct{ R, C int }

// Board is one player's bubbles, indexed [row][column], row 0 against the
// ceiling.  Odd rows sit half a bubble to the right of even ones and so
// hold one bubble fewer.  It has a row more than the field has room for,
// to hold a bubble stuck past the line.
type Board [Rows + 1][Cols]uint8

// width is how many cells row r has.
func width(r int) int { return Cols - r%2 }

func (b *Board) inside(s Spot) bool {
	return s.R >= 0 && s.R < len(b) && s.C >= 0 && s.C < width(s.R)
}

func (b *Board) at(s Spot) uint8 { return b[s.R][s.C] }

// ceiling is how far down the field the ceiling is after it has come down
// drop rows.
func ceiling(drop int) float64 { return FieldTop + float64(drop)*RowH }

// center is the middle of cell s with the ceiling down drop rows.
func center(s Spot, drop int) (x, y float64) {
	x = FieldL + R + float64(s.C)*2*R + float64(s.R%2)*R
	return x, ceiling(drop) + R + float64(s.R)*RowH
}

// neighbours are the cells touching s, inside the board or not.
func neighbours(s Spot) [6]Spot {
	// In an odd row the cells above and below are the same column and
	// the one to its right; in an even row, the same column and the one
	// to its left.
	d := -1 + s.R%2*2
	return [6]Spot{
		{s.R, s.C - 1}, {s.R, s.C + 1},
		{s.R - 1, s.C}, {s.R - 1, s.C + d},
		{s.R + 1, s.C}, {s.R + 1, s.C + d},
	}
}

// count is how many bubbles the board holds.
func (b *Board) count() int {
	n := 0
	for r := range b {
		for c := range width(r) {
			if b[r][c] != Empty {
				n++
			}
		}
	}
	return n
}

// colours is the colours on the board, in order, each once.
func (b *Board) colours() []uint8 {
	var seen [Colors + 1]bool
	for r := range b {
		for c := range width(r) {
			seen[b[r][c]] = true
		}
	}
	var out []uint8
	for c := uint8(1); c <= Colors; c++ {
		if seen[c] {
			out = append(out, c)
		}
	}
	return out
}

// pick is the colour a draw of r comes to for the board: one of the
// colours still on it, so that no bubble is dealt that can't be matched.
// An empty board is dealt from every colour.
func (b *Board) pick(r uint32) uint8 {
	cs := b.colours()
	if len(cs) == 0 {
		return uint8(r%Colors) + 1
	}
	return cs[int(r%uint32(len(cs)))]
}

// over says whether any bubble is past the line, with the ceiling down
// drop rows.
func (b *Board) over(drop int) bool {
	for r := max(0, Rows-drop); r < len(b); r++ {
		for c := range width(r) {
			if b[r][c] != Empty {
				return true
			}
		}
	}
	return false
}

// Shot is a bubble in flight.
type Shot struct {
	X, Y   float64
	VX, VY float64
	Color  uint8
}

// aimed is a shot of colour from the launcher at x, at deg degrees
// anticlockwise from rightward, so 90 is straight up.
func aimed(x float64, deg float64, color uint8) Shot {
	sin, cos := math.Sincos(deg * math.Pi / 180)
	return Shot{X: x, Y: LaunchY, VX: ShotSpeed * cos, VY: -ShotSpeed * sin, Color: color}
}

// advance moves s frac of a tick, bouncing it off the side walls.  It
// says whether it bounced, and whether it has touched the ceiling or a
// bubble and must stop.
func (b *Board) advance(s *Shot, drop int, frac float64) (bounced, stuck bool) {
	s.X += s.VX * frac
	s.Y += s.VY * frac
	switch {
	case s.X < FieldL+R:
		s.X, s.VX, bounced = 2*(FieldL+R)-s.X, math.Abs(s.VX), true
	case s.X > FieldR-R:
		s.X, s.VX, bounced = 2*(FieldR-R)-s.X, -math.Abs(s.VX), true
	}
	return bounced, s.Y-R <= ceiling(drop) || b.touches(s.X, s.Y, drop)
}

// touches says whether a bubble at (x, y) is within Touch of any on the
// board.  It looks only at the rows and columns nearby.
func (b *Board) touches(x, y float64, drop int) bool {
	r0 := int(math.Floor((y - ceiling(drop) - R) / RowH))
	c0 := int(math.Floor((x - FieldL - R) / (2 * R)))
	for r := r0 - 1; r <= r0+2; r++ {
		for c := c0 - 1; c <= c0+2; c++ {
			s := Spot{r, c}
			if !b.inside(s) || b.at(s) == Empty {
				continue
			}
			bx, by := center(s, drop)
			if dx, dy := bx-x, by-y; dx*dx+dy*dy < Touch*Touch {
				return true
			}
		}
	}
	return false
}

// attached says whether a bubble in cell s would hold: against the
// ceiling, or touching another.
func (b *Board) attached(s Spot) bool {
	if s.R == 0 {
		return true
	}
	for _, n := range neighbours(s) {
		if b.inside(n) && b.at(n) != Empty {
			return true
		}
	}
	return false
}

// snap is the empty cell nearest (x, y) where a bubble stuck there would
// hold, and false if there's none.
func (b *Board) snap(x, y float64, drop int) (Spot, bool) {
	best, far, found := Spot{}, math.Inf(1), false
	for r := range min(len(b), Rows-drop+1) {
		for c := range width(r) {
			s := Spot{r, c}
			if b.at(s) != Empty || !b.attached(s) {
				continue
			}
			cx, cy := center(s, drop)
			if d := (cx-x)*(cx-x) + (cy-y)*(cy-y); d < far {
				best, far, found = s, d, true
			}
		}
	}
	return best, found
}

// fly moves s until it stops, and says where it sticks and how many times
// it bounced on the way.  It's how the CPU looks ahead.
func (b *Board) fly(s Shot, drop int) (Spot, int, bool) {
	bounces := 0
	for range 4000 {
		bounced, stuck := b.advance(&s, drop, Sub/ShotSpeed)
		if bounced {
			bounces++
		}
		if stuck {
			spot, ok := b.snap(s.X, s.Y, drop)
			return spot, bounces, ok
		}
	}
	return Spot{}, bounces, false
}

// Bubble is a bubble that has left the board, for the renderer to show
// going: where it was and its colour.
type Bubble struct {
	Spot
	Color uint8
}

// group is the cells joined to s through cells of its colour, s among
// them.
func (b *Board) group(s Spot) []Spot {
	color := b.at(s)
	var seen [Rows + 1][Cols]bool
	seen[s.R][s.C] = true
	out := []Spot{s}
	for i := 0; i < len(out); i++ {
		for _, n := range neighbours(out[i]) {
			if b.inside(n) && !seen[n.R][n.C] && b.at(n) == color {
				seen[n.R][n.C] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// hanging is the bubbles no longer held to the ceiling through others.
func (b *Board) hanging() []Spot {
	var held [Rows + 1][Cols]bool
	var queue []Spot
	for c := range width(0) {
		if b[0][c] != Empty {
			held[0][c] = true
			queue = append(queue, Spot{0, c})
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, n := range neighbours(queue[i]) {
			if b.inside(n) && !held[n.R][n.C] && b.at(n) != Empty {
				held[n.R][n.C] = true
				queue = append(queue, n)
			}
		}
	}
	var out []Spot
	for r := range b {
		for c := range width(r) {
			if b[r][c] != Empty && !held[r][c] {
				out = append(out, Spot{r, c})
			}
		}
	}
	return out
}

// take empties the cells, returning the bubbles that were in them.
func (b *Board) take(spots []Spot) []Bubble {
	out := make([]Bubble, len(spots))
	for i, s := range spots {
		out[i] = Bubble{s, b.at(s)}
		b[s.R][s.C] = Empty
	}
	return out
}

// stick puts a bubble of colour in cell s, then pops it with its group if
// that's Pop or more, and lets fall anything that leaves hanging.  It
// returns what popped and what fell.
func (b *Board) stick(s Spot, color uint8) (popped, fell []Bubble) {
	b[s.R][s.C] = color
	g := b.group(s)
	if len(g) < Pop {
		return nil, nil
	}
	popped = b.take(g)
	return popped, b.take(b.hanging())
}

// rows writes the board a string a row, top to bottom, with colorChars,
// odd rows a character shorter.  Rows below the last bubble are left off.
func (b *Board) rows() []string {
	var out []string
	last := -1
	for r := range b {
		var sb strings.Builder
		for c := range width(r) {
			sb.WriteByte(colorChars[b[r][c]])
			if b[r][c] != Empty {
				last = r
			}
		}
		out = append(out, sb.String())
	}
	return out[:last+1]
}

// parse reads a board written as rows writes it, top to bottom; spaces
// are ignored, so that odd rows can be set in by one.
func parse(rows ...string) Board {
	var b Board
	for r, row := range rows {
		row = strings.ReplaceAll(row, " ", "")
		for c := range min(len(row), width(r)) {
			b[r][c] = uint8(strings.IndexByte(colorChars, row[c]))
		}
	}
	return b
}
