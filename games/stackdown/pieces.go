package stackdown

// Cell is a square in a well: X counts columns from the left, Y rows from
// the top.
type Cell struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// shapes are the seven four-square pieces, each as the size of the square
// box it turns in and the cells it fills there before any turning.
var shapes = [Kinds]struct {
	n     int
	cells [4]Cell
}{
	{4, [4]Cell{{0, 1}, {1, 1}, {2, 1}, {3, 1}}}, // bar
	{2, [4]Cell{{0, 0}, {1, 0}, {0, 1}, {1, 1}}}, // square
	{3, [4]Cell{{1, 0}, {0, 1}, {1, 1}, {2, 1}}}, // tee
	{3, [4]Cell{{1, 0}, {2, 0}, {0, 1}, {1, 1}}}, // step rising right
	{3, [4]Cell{{0, 0}, {1, 0}, {1, 1}, {2, 1}}}, // step rising left
	{3, [4]Cell{{0, 0}, {0, 1}, {1, 1}, {2, 1}}}, // hook left
	{3, [4]Cell{{2, 0}, {0, 1}, {1, 1}, {2, 1}}}, // hook right
}

const Kinds = 7

// turns holds each piece's cells in each of its four orientations, each a
// quarter turn clockwise from the one before, within the piece's box.
var turns [Kinds][4][4]Cell

func init() {
	for k, s := range shapes {
		turns[k][0] = s.cells
		for r := 1; r < 4; r++ {
			for i, c := range turns[k][r-1] {
				turns[k][r][i] = Cell{s.n - 1 - c.Y, c.X}
			}
		}
	}
}

// Piece is a piece in a well: which kind, how it's turned, and where its
// box's top left corner is.
type Piece struct {
	Kind int `json:"kind"`
	Rot  int `json:"rot"`
	X    int `json:"x"`
	Y    int `json:"y"`
}

// Cells is where the piece's four squares are in the well.
func (p Piece) Cells() [4]Cell {
	cs := turns[p.Kind][p.Rot]
	for i := range cs {
		cs[i].X += p.X
		cs[i].Y += p.Y
	}
	return cs
}

// spawnPiece is a fresh piece of kind k, unturned, centered at the top.
func spawnPiece(k int) Piece {
	return Piece{Kind: k, X: (Cols - shapes[k].n + 1) / 2}
}
