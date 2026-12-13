package stackdown

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think int     // ticks spent looking at a new piece before acting
	move  int     // ticks between button presses
	blur  float64 // standard deviation of the error in judging a placement
}

var skills = []skill{
	game.Easy:   {think: 40, move: 7, blur: 2.5},
	game.Normal: {think: 18, move: 4, blur: 0.8},
	game.Hard:   {think: 6, move: 2, blur: 0.3},
}

// GiveUp is how many presses a CPU spends steering a piece before it drops
// it wherever it is, in case its plan can't be reached.
const GiveUp = 16

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	piece   int // which of its pieces the current plan is for, counting from 1
	wait    int
	planned bool
	target  Piece
	presses int
}

// Think picks a spot for each new piece once it has had a look at it, then
// steers the piece there a press at a time, turning first, then sliding,
// then slamming it down.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if pl.Out {
		return game.Input{}
	}
	if pl.Placed+1 != c.piece {
		c.piece, c.wait, c.planned, c.presses = pl.Placed+1, c.skill.think, false, 0
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if !c.planned {
		c.target = best(&pl.Board, pl.Piece, func() float64 { return c.rng.NormFloat64() * c.skill.blur })
		c.planned = true
	}
	c.wait = c.skill.move - 1
	c.presses++

	var press game.Buttons
	switch p := pl.Piece; {
	case c.presses > GiveUp:
		press = game.Up
	case p.Rot != c.target.Rot && (c.target.Rot-p.Rot+4)%4 == 3:
		press = game.A
	case p.Rot != c.target.Rot:
		press = game.B
	case p.X < c.target.X:
		press = game.Right
	case p.X > c.target.X:
		press = game.Left
	default:
		press = game.Up
	}
	return game.Input{Pressed: press}
}

// best is the placement of p that rates highest, trying every turn and
// every column from where p is now and dropping it straight down.  Each
// rating has blur() added, to model misjudgment.
func best(b *Board, p Piece, blur func() float64) Piece {
	pick, top := p, 0.0
	first := true
	for rot := range 4 {
		for x := -2; x < Cols; x++ {
			try := Piece{Kind: p.Kind, Rot: rot, X: x, Y: p.Y}
			if !b.fits(try) {
				continue
			}
			try = b.drop(try)
			after := *b
			cleared := after.place(try)
			score := rate(&after, cleared) + blur()
			if first || score > top {
				pick, top, first = try, score, false
			}
		}
	}
	return pick
}

// rate is the well-known linear rating of a board after a placement: it
// likes cleared lines and dislikes tall columns, covered holes and a ragged
// surface.  The weights are the ones commonly found by tuning a player like
// this with a genetic search.
func rate(b *Board, cleared int) float64 {
	var heights [Cols]int
	holes := 0
	for x := range Cols {
		roof := false
		for y := range Rows {
			switch {
			case b[y][x] != Empty && !roof:
				roof, heights[x] = true, Rows-y
			case b[y][x] == Empty && roof:
				holes++
			}
		}
	}
	total, bumps := 0, 0
	for x, h := range heights {
		total += h
		if x > 0 {
			bumps += max(h-heights[x-1], heights[x-1]-h)
		}
	}
	return -0.51*float64(total) + 0.76*float64(cleared) - 0.36*float64(holes) - 0.18*float64(bumps)
}
