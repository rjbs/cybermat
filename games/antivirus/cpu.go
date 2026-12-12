package antivirus

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think int     // ticks spent looking at a new capsule before acting
	move  int     // ticks between button presses
	blur  float64 // standard deviation of the error in judging a placement
	ahead bool    // whether it plans for the next capsule too
}

var skills = []skill{
	game.Easy:   {think: 30, move: 7, blur: 2},
	game.Normal: {think: 14, move: 4, blur: 1, ahead: true},
	game.Hard:   {think: 6, move: 2, blur: 0.2, ahead: true},
}

// GiveUp is how many presses a CPU spends steering a capsule before it
// drops it wherever it is, in case its plan can't be reached.
const GiveUp = 14

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	capsule int // which of its capsules the current plan is for, counting from 1
	wait    int
	planned bool
	target  Capsule
	presses int
}

// Think picks a spot for each new capsule once it has had a look at it,
// then steers the capsule there a press at a time, turning first, then
// sliding, then holding it down.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if pl.Out || !pl.Live {
		return game.Input{}
	}
	if pl.Placed+1 != c.capsule {
		c.capsule, c.wait, c.planned, c.presses = pl.Placed+1, c.skill.think, false, 0
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if !c.planned {
		var next *[2]uint8
		if c.skill.ahead {
			next = &g.queue[pl.Next%QueueLen]
		}
		c.target = best(&pl.Board, pl.Capsule, next, func() float64 { return c.rng.NormFloat64() * c.skill.blur })
		c.planned = true
	}

	now := pl.Capsule
	if c.presses > GiveUp || now.Rot == c.target.Rot && now.X == c.target.X {
		return game.Input{Held: game.Down}
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	c.wait = c.skill.move - 1
	c.presses++
	var press game.Buttons
	switch {
	case now.Rot != c.target.Rot && (c.target.Rot-now.Rot+4)%4 == 3:
		press = game.B
	case now.Rot != c.target.Rot:
		press = game.Up
	case now.X < c.target.X:
		press = game.Right
	default:
		press = game.Left
	}
	return game.Input{Pressed: press}
}

// placements is every spot c could be steered to and dropped, as reached
// by turning where it is, then sliding along its row.
func placements(b *Board, c Capsule) []Capsule {
	var out []Capsule
	for rot := range 4 {
		turned := c
		turned.Rot = rot
		if !b.fits(turned) {
			turned.Y++
			if !b.fits(turned) {
				continue
			}
		}
		for _, dx := range [2]int{-1, 1} {
			for x := turned.X; ; x += dx {
				try := turned
				try.X = x
				if !b.fits(try) {
					break
				}
				if dx > 0 || x != turned.X {
					out = append(out, b.drop(try))
				}
			}
		}
	}
	return out
}

// best is the placement of c that rates highest.  Each rating has blur()
// added, to model misjudgment.  Given the next capsule, it rates each
// placement by the best that capsule could then do from the top.
func best(b *Board, c Capsule, next *[2]uint8, blur func() float64) Capsule {
	pick, top, first := c, 0.0, true
	for _, try := range placements(b, c) {
		after := *b
		score := rate(&after, try)
		if next != nil {
			follow := Capsule{Colors: *next, X: Cols/2 - 1}
			if after.fits(follow) {
				then := -1e9
				for _, t := range placements(&after, follow) {
					again := after
					then = max(then, rate(&again, t))
				}
				score += 0.6 * then
			} else {
				score -= 1000
			}
		}
		score += blur()
		if first || score > top {
			pick, top, first = try, score, false
		}
	}
	return pick
}

// rate places c in b, resolves it, and says how good that was.  It likes
// killing viruses, clearing lines and sending junk, and setting halves
// against cells of their own color, toward lines.  It dislikes covering a
// virus with another color, building high, and above all crowding the
// spot where capsules come in.
func rate(b *Board, c Capsule) float64 {
	score := 0.0
	b.place(c)
	links := c.links()
	for i, s := range c.Cells() {
		color := c.Colors[i]
		for _, dir := range [4]uint8{Up, Right, Down, Left} {
			if dir == links[i] {
				continue
			}
			run := 0
			for t := s.step(dir); inside(t) && b.at(t).Kind != Empty && b.at(t).Color == color; t = t.step(dir) {
				run++
			}
			w := 1.0
			if dir == Up || dir == Down {
				w = 1.4
			}
			score += w * float64(run)
		}
		if below := s.step(Down); inside(below) && b.at(below).Kind != Empty && b.at(below).Color != color {
			score -= 1.5
		}
	}

	lines, killed := b.resolve()
	score += 14*float64(killed) + 2*float64(len(lines))
	if len(lines) >= 2 {
		score += 2 * float64(len(lines))
	}

	for x := range Cols {
		height, buried := 0, 0
		for y := range Rows {
			cell := b[y][x]
			if cell.Kind == Empty {
				continue
			}
			if height == 0 {
				height = Rows - y
			}
			if cell.Kind == Virus {
				// Every cell over a virus that isn't its color must go
				// before the virus can.
				for yy := y - 1; yy >= 0; yy-- {
					if o := b[yy][x]; o.Kind != Empty && o.Color != cell.Color {
						buried++
					}
				}
			}
		}
		score -= 0.15*float64(height) + 1.2*float64(buried)
		if height > Rows-5 {
			score -= 3 * float64(height-(Rows-5))
			if x == Cols/2-1 || x == Cols/2 {
				score -= 40
			}
		}
	}
	return score
}
