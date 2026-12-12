package gridlock

import (
	"math"
	"math/bits"
)

// The track is Lanes rounded rectangles, one inside the next, about a
// block in the middle of the play area.  Lane 0 is the outermost.  Each
// lane's corners are rounded to the same radius, Round, so lanes are Gap
// apart along their sides and further apart across a corner.
//
// A place on a lane is its arc length S, measured clockwise from the
// middle of the lane's top side.  The four junctions, where the walls
// between lanes are open and a car may cross to the next lane, are at the
// middles of the four sides: a quarter of the way round apiece, at S =
// j·Len/4 for junction j, counted clockwise from the top.
const (
	CX, CY = W / 2, H / 2
	Lanes  = 5
	Gap    = 48.0
	// OuterW and OuterH are lane 0's half width and half height.
	OuterW, OuterH = 340.0, 255.0
	Round          = 20.0
	// JunctionW is how wide the opening in the walls is at a junction.
	JunctionW = 44.0
	// DotSpacing is about how far apart the dots on a lane are.
	DotSpacing = 42.0
)

// Lane is one lane of the track.
type Lane struct {
	HW  float64 `json:"hw"`  // half width, to the lane's middle
	HH  float64 `json:"hh"`  // half height
	Len float64 `json:"len"` // the whole way round
	// Dots is how many dots the lane has, evenly spaced round it, and
	// First is the index of the first of them among all the track's.
	Dots  int `json:"dots"`
	First int `json:"first"`
}

// Quarter is how far it is from one of l's junctions to the next.
func (l Lane) Quarter() float64 { return l.Len / 4 }

// DotAt is where l's dot i is, as an arc length: halfway along the i'th
// of equal stretches, so that no dot sits in a junction and every dot has
// a mirror image across the track's upright middle.
func (l Lane) DotAt(i int) float64 { return (float64(i) + 0.5) * l.Len / float64(l.Dots) }

// Track is every lane, outermost first, and N how many dots it has.
var Track, N = track()

func track() ([Lanes]Lane, int) {
	var t [Lanes]Lane
	n := 0
	for i := range t {
		hw, hh := OuterW-Gap*float64(i), OuterH-Gap*float64(i)
		l := Lane{HW: hw, HH: hh, Len: 4*(hw+hh) - (8-2*math.Pi)*Round, First: n}
		l.Dots = 4 * int(math.Round(l.Quarter()/DotSpacing))
		n += l.Dots
		t[i] = l
	}
	return t, n
}

// Point is where on lane l arc length s is, and which way clockwise
// travel heads there, in radians with y down.
//
// The track is symmetric about both its middle lines, so every point is
// a reflection of one in the first quarter, from the top junction to the
// right one: the second quarter is the first reflected top to bottom and
// run backwards, the third is the first turned half way round, and the
// fourth is the first reflected side to side and run backwards.
func Point(l int, s float64) (x, y, heading float64) {
	ln := Track[l]
	q := ln.Quarter()
	s = wrap(s, ln.Len)
	j := min(int(s/q), 3)
	d := s - float64(j)*q
	if j == 1 || j == 3 {
		d = q - d
	}
	x, y, h := quarter(ln.HW, ln.HH, d)
	switch j {
	case 1:
		y, h = -y, math.Pi-h
	case 2:
		x, y, h = -x, -y, h+math.Pi
	case 3:
		x, h = -x, -h
	}
	return CX + x, CY + y, h
}

// quarter is where d along the first quarter of a lane hw by hh is,
// relative to the middle of the track, and the heading there: along the
// top to the corner, round it, and down the right side.
func quarter(hw, hh, d float64) (x, y, h float64) {
	top := hw - Round
	arc := math.Pi / 2 * Round
	switch {
	case d <= top:
		return d, -hh, 0
	case d <= top+arc:
		a := -math.Pi/2 + (d-top)/Round
		return hw - Round + Round*math.Cos(a), -hh + Round + Round*math.Sin(a), a + math.Pi/2
	}
	return hw, -hh + Round + d - top - arc, math.Pi / 2
}

// wrap is s brought into [0, n).
func wrap(s, n float64) float64 {
	s = math.Mod(s, n)
	if s < 0 {
		s += n
	}
	return s
}

// Dots is which of the track's dots are still there, one bit each.
type Dots [(maxDots + 63) / 64]uint64

// maxDots is room enough for the track's dots, which come to fewer.
const maxDots = 256

func (d *Dots) Has(i int) bool { return d[i/64]&(1<<(i%64)) != 0 }
func (d *Dots) Take(i int)     { d[i/64] &^= 1 << (i % 64) }
func (d *Dots) Put(i int)      { d[i/64] |= 1 << (i % 64) }

// Left is how many dots there are.
func (d *Dots) Left() int {
	n := 0
	for _, w := range d {
		n += bits.OnesCount64(w)
	}
	return n
}

// full is every dot of the track.
func full() Dots {
	var d Dots
	for i := range N {
		d.Put(i)
	}
	return d
}

// Hex is the dots as hex digits, four dots to a digit, the lowest-
// numbered dot in each digit's lowest bit.
func (d *Dots) Hex() string {
	b := make([]byte, (N+3)/4)
	for i := range b {
		v := 0
		for k := range 4 {
			if j := i*4 + k; j < N && d.Has(j) {
				v |= 1 << k
			}
		}
		b[i] = "0123456789abcdef"[v]
	}
	return string(b)
}
