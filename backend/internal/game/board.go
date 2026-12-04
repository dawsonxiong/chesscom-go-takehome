// Package game implements the rules of Go: legal moves, captures, positional
// superko, passing, dead-stone marking and area scoring.
//
// It is deliberately free of I/O so that every rule can be unit tested and the
// HTTP layer is a thin adapter around it. The server is the single source of
// truth for legality; clients only render what this package reports.
package game

// Color is the occupant of an intersection.
type Color uint8

const (
	Empty Color = iota
	Black
	White
)

// Opponent returns the other player's color. Empty has no opponent.
func (c Color) Opponent() Color {
	switch c {
	case Black:
		return White
	case White:
		return Black
	}
	return Empty
}

func (c Color) String() string {
	switch c {
	case Black:
		return "black"
	case White:
		return "white"
	}
	return "empty"
}

// Point is a board coordinate. X is the column (0 = left), Y is the row (0 = top).
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// board is a square grid stored row-major. Internally the engine works with
// flat indices; Points only appear at the package boundary.
type board struct {
	size  int
	cells []Color
}

func newBoard(size int) board {
	return board{size: size, cells: make([]Color, size*size)}
}

func (b board) clone() board {
	cells := make([]Color, len(b.cells))
	copy(cells, b.cells)
	return board{size: b.size, cells: cells}
}

func (b board) inBounds(p Point) bool {
	return p.X >= 0 && p.Y >= 0 && p.X < b.size && p.Y < b.size
}

func (b board) index(p Point) int { return p.Y*b.size + p.X }

func (b board) point(i int) Point { return Point{X: i % b.size, Y: i / b.size} }

// neighbors appends the orthogonal neighbours of i to dst and returns it.
// Passing a reusable buffer keeps the hot path allocation-free.
func (b board) neighbors(i int, dst []int) []int {
	x, y := i%b.size, i/b.size
	if x > 0 {
		dst = append(dst, i-1)
	}
	if x < b.size-1 {
		dst = append(dst, i+1)
	}
	if y > 0 {
		dst = append(dst, i-b.size)
	}
	if y < b.size-1 {
		dst = append(dst, i+b.size)
	}
	return dst
}

// group returns the chain of same-colored stones connected to i and the
// number of distinct empty points (liberties) adjacent to that chain.
func (b board) group(i int) (stones []int, liberties int) {
	color := b.cells[i]
	seen := make([]bool, len(b.cells))
	libSeen := make([]bool, len(b.cells))
	stack := []int{i}
	seen[i] = true
	var nbuf [4]int
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		stones = append(stones, cur)
		for _, n := range b.neighbors(cur, nbuf[:0]) {
			switch {
			case b.cells[n] == Empty && !libSeen[n]:
				libSeen[n] = true
				liberties++
			case b.cells[n] == color && !seen[n]:
				seen[n] = true
				stack = append(stack, n)
			}
		}
	}
	return stones, liberties
}

// key encodes the whole-board position for superko detection. It is exact
// (no hashing), so there are no collisions to reason about.
func (b board) key() string {
	buf := make([]byte, len(b.cells))
	for i, c := range b.cells {
		buf[i] = byte(c)
	}
	return string(buf)
}

// place puts color at i, removes any opponent chains left without liberties
// and returns the resulting board and the number of stones captured. It does
// not check legality; see Game.check.
func (b board) place(i int, color Color) (board, int) {
	next := b.clone()
	next.cells[i] = color
	captured := 0
	var nbuf [4]int
	for _, n := range next.neighbors(i, nbuf[:0]) {
		if next.cells[n] != color.Opponent() {
			continue
		}
		stones, libs := next.group(n)
		if libs > 0 {
			continue
		}
		for _, s := range stones {
			next.cells[s] = Empty
		}
		captured += len(stones)
	}
	return next, captured
}
