package ricochet

// layouts are the walls a round may be played on, a row a string, written
// with cellChars: '.' empty, 'o' a brick, 'O' one that takes two hits, '#'
// one that can't be broken.  Each fits in Cols by Rows, and has between
// forty and sixty bricks to break.
var layouts = [][]string{
	{ // a gate: a frame around a court, two posts inside
		"..ooooooooo..",
		".oOoooooooOo.",
		".oo.......oo.",
		".oo..#.#..oo.",
		".oo.......oo.",
		".oooooOooooo.",
		"..ooooooooo..",
		".............",
		".............",
	},
	{ // a funnel narrowing to a spout
		"ooooooooooooo",
		"oO.........Oo",
		".ooo.....ooo.",
		"..ooo...ooo..",
		"...oooOooo...",
		"#...ooooo...#",
		".....ooo.....",
		"......O......",
		".............",
	},
	{ // two cells, each with a core, and a bar beneath them
		"ooooo...ooooo",
		"oo.oo...oo.oo",
		"o.O.o...o.O.o",
		"oo.oo...oo.oo",
		"ooooo...ooooo",
		".............",
		"..oOoooooOo..",
		".............",
		".............",
	},
	{ // an hourglass, pinned at the waist
		"ooooooooooooo",
		".ooOoooooOoo.",
		"...ooooooo...",
		"....#ooo#....",
		"...ooooooo...",
		".ooOoooooOoo.",
		".............",
		".............",
		".............",
	},
	{ // three towers on a ledge
		".ooo..o..ooo.",
		".oOo.ooo.oOo.",
		".ooo.oOo.ooo.",
		".ooo.ooo.ooo.",
		".#.........#.",
		"ooooooooooooo",
		".............",
		".............",
		".............",
	},
}
