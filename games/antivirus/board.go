package antivirus

import (
	"math/rand/v2"
	"strings"
)

// Colors is how many colors viruses and capsule halves come in.  They're
// written by letter: amber, green, violet.
const Colors = 3

const colorChars = "agv"

const (
	Amber = iota
	Green
	Violet
)

// What a cell of a bottle holds.
const (
	Empty = iota
	Virus
	Half // half of a capsule, still joined to its partner or not
)

// Which neighbor a capsule half is joined to, if any.
const (
	Alone = iota
	Up
	Right
	Down
	Left
)

const linkChars = ".u(n)"

var linkStep = [5]Spot{{0, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}}

var opposite = [5]uint8{Alone, Down, Left, Up, Right}

// Spot is a place in a bottle: X counts columns from the left, Y rows from
// the top.
type Spot struct{ X, Y int }

func (s Spot) step(link uint8) Spot {
	d := linkStep[link]
	return Spot{s.X + d.X, s.Y + d.Y}
}

type Cell struct {
	Kind  uint8
	Color uint8
	Link  uint8 // for a half, which way its partner is
}

// Board is a bottle's settled contents, indexed [row][column], row 0 at
// the top.
type Board [Rows][Cols]Cell

func (b *Board) at(s Spot) *Cell { return &b[s.Y][s.X] }

func inside(s Spot) bool { return s.X >= 0 && s.X < Cols && s.Y >= 0 && s.Y < Rows }

func (b *Board) free(s Spot) bool { return inside(s) && b.at(s).Kind == Empty }

// Capsule is a falling capsule: its two halves' colors, how it's turned,
// and where its pivot is.  The pivot is its bottom left cell, which a turn
// keeps in place, so a capsule turned upright stands on its left half's
// spot and one laid flat lies right from its lower half's.
type Capsule struct {
	Colors [2]uint8
	Rot    int
	X, Y   int
}

// turns places each half, by rotation, relative to the pivot.  Each
// rotation is a quarter turn clockwise from the one before: half 0 goes
// from the left to the top, to the right, to the bottom.
var turns = [4][2]Spot{
	{{0, 0}, {1, 0}},
	{{0, -1}, {0, 0}},
	{{1, 0}, {0, 0}},
	{{0, 0}, {0, -1}},
}

func (c Capsule) Cells() [2]Spot {
	var cs [2]Spot
	for i, d := range turns[c.Rot] {
		cs[i] = Spot{c.X + d.X, c.Y + d.Y}
	}
	return cs
}

// links is which way each half's partner lies.
func (c Capsule) links() [2]uint8 {
	switch c.Rot {
	case 0:
		return [2]uint8{Right, Left}
	case 1:
		return [2]uint8{Down, Up}
	case 2:
		return [2]uint8{Left, Right}
	}
	return [2]uint8{Up, Down}
}

func (b *Board) fits(c Capsule) bool {
	for _, s := range c.Cells() {
		if !b.free(s) {
			return false
		}
	}
	return true
}

// drop is c moved straight down as far as it will go.
func (b *Board) drop(c Capsule) Capsule {
	for {
		down := c
		down.Y++
		if !b.fits(down) {
			return c
		}
		c = down
	}
}

// place sets c's halves into the board, joined.
func (b *Board) place(c Capsule) {
	links := c.links()
	for i, s := range c.Cells() {
		*b.at(s) = Cell{Kind: Half, Color: c.Colors[i], Link: links[i]}
	}
}

// Marks is a set of cells, as for those about to be cleared.
type Marks [Rows][Cols]bool

// matches finds every line of four or more cells of one color, across or
// down, viruses and halves alike.  It returns the cells in them, and each
// line's color, lines across before lines down.
func (b *Board) matches() (doomed Marks, lines []uint8) {
	line := func(start Spot, dir uint8, n int) {
		d := linkStep[dir]
		at := func(i int) *Cell { return &b[start.Y+i*d.Y][start.X+i*d.X] }
		for i := 0; i < n; {
			c := at(i)
			j := i + 1
			for c.Kind != Empty && j < n && at(j).Kind != Empty && at(j).Color == c.Color {
				j++
			}
			if c.Kind != Empty && j-i >= 4 {
				lines = append(lines, c.Color)
				for k := i; k < j; k++ {
					doomed[start.Y+k*d.Y][start.X+k*d.X] = true
				}
			}
			i = j
		}
	}
	for y := range Rows {
		line(Spot{0, y}, Right, Cols)
	}
	for x := range Cols {
		line(Spot{x, 0}, Down, Rows)
	}
	return doomed, lines
}

// remove empties the doomed cells, leaving any half whose partner went
// alone.  It returns where the viruses it removed were.
func (b *Board) remove(doomed *Marks) (killed []Spot) {
	for y := range Rows {
		for x := range Cols {
			if !doomed[y][x] {
				continue
			}
			s := Spot{x, y}
			c := b.at(s)
			if c.Kind == Virus {
				killed = append(killed, s)
			}
			if c.Kind == Half && c.Link != Alone {
				b.at(s.step(c.Link)).Link = Alone
			}
			*c = Cell{}
		}
	}
	return killed
}

// settle moves every capsule half with nothing under it down a row, a
// joined pair only if neither half is held up, and reports whether
// anything moved.  It works from the bottom up, so a stack with nothing
// under it falls as one.
func (b *Board) settle() bool {
	moved := false
	for y := Rows - 2; y >= 0; y-- {
		for x := range Cols {
			s := Spot{x, y}
			c := *b.at(s)
			if c.Kind != Half {
				continue
			}
			// A pair moves when its bottom half (upright) or its left half
			// (flat) is reached; its other half is skipped.
			var unit []Spot
			switch c.Link {
			case Alone:
				unit = []Spot{s}
			case Up:
				unit = []Spot{s, s.step(Up)}
			case Right:
				unit = []Spot{s, s.step(Right)}
			default:
				continue
			}
			if !b.free(Spot{x, y + 1}) || c.Link == Right && !b.free(Spot{x + 1, y + 1}) {
				continue
			}
			for _, u := range unit {
				b[u.Y+1][u.X] = b[u.Y][u.X]
				b[u.Y][u.X] = Cell{}
			}
			moved = true
		}
	}
	return moved
}

// resolve clears lines and lets halves fall until the board is still, all
// at once.  It returns the colors of the lines cleared and how many
// viruses went with them.
func (b *Board) resolve() (lines []uint8, killed int) {
	for {
		doomed, ls := b.matches()
		if len(ls) == 0 {
			return lines, killed
		}
		lines = append(lines, ls...)
		killed += len(b.remove(&doomed))
		for b.settle() {
		}
	}
}

func (b *Board) viruses() int {
	n := 0
	for _, row := range b {
		for _, c := range row {
			if c.Kind == Virus {
				n++
			}
		}
	}
	return n
}

// allowed says whether a virus of color c may go at s: none of that color
// may be two cells from it across or down.  It's the original's rule, and
// it keeps any three of a color from starting in a line.
func (b *Board) allowed(s Spot, c uint8) bool {
	for _, d := range linkStep[1:] {
		t := Spot{s.X + 2*d.X, s.Y + 2*d.Y}
		if inside(t) && b.at(t).Kind == Virus && b.at(t).Color == c {
			return false
		}
	}
	return true
}

// infect places n viruses at random in the rows from VirusTop down.  Their
// colors take turns, but a virus that may not have its turn's color under
// the placing rule gets the next color that's allowed, or a new spot.
func infect(rng *rand.Rand, n int) Board {
	var b Board
	for i := 0; i < n; {
		s := Spot{rng.IntN(Cols), VirusTop + rng.IntN(Rows-VirusTop)}
		if b.at(s).Kind != Empty {
			continue
		}
		for k := range Colors {
			if c := uint8((i + k) % Colors); b.allowed(s, c) {
				*b.at(s) = Cell{Kind: Virus, Color: c}
				i++
				break
			}
		}
	}
	return b
}

// rows writes the board a row a string, two characters a cell: '..' is
// empty, a virus is its color's capital and '.', and a half its color's
// letter and which end of a capsule it is: '(' the left, ')' the right,
// 'n' the top, 'u' the bottom, or '.' for a half alone.  A cell in doomed is written
// with '*' second, whatever it is.
func (b *Board) rows(doomed *Marks) []string {
	out := make([]string, 0, Rows)
	for y, row := range b {
		var sb strings.Builder
		for x, c := range row {
			mark := byte('.')
			switch c.Kind {
			case Empty:
				sb.WriteString("..")
				continue
			case Virus:
				sb.WriteByte(colorChars[c.Color] - 'a' + 'A')
			case Half:
				sb.WriteByte(colorChars[c.Color])
				mark = linkChars[c.Link]
			}
			if doomed != nil && doomed[y][x] {
				mark = '*'
			}
			sb.WriteByte(mark)
		}
		out = append(out, sb.String())
	}
	return out
}
