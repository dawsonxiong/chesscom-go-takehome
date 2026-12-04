package game

import (
	"fmt"
	"sort"
	"strconv"
)

// ToggleDead marks or unmarks the whole chain at p as dead. Either player may
// toggle; any change withdraws both players' acceptance so nobody can be
// committed to a count they have not seen.
func (g *Game) ToggleDead(color Color, p Point) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if g.status != StatusScoring {
		return ErrNotScoring
	}
	if !g.board.inBounds(p) {
		return ErrOutOfBounds
	}
	i := g.board.index(p)
	if g.board.cells[i] == Empty {
		return ErrNoStone
	}
	stones, _ := g.board.group(i)
	markDead := !g.dead[i]
	for _, s := range stones {
		if markDead {
			g.dead[s] = true
		} else {
			delete(g.dead, s)
		}
	}
	g.accepted = [3]bool{}
	return nil
}

// Accept records color's agreement with the current dead-stone marking. When
// both players have accepted, the game is scored and finished.
func (g *Game) Accept(color Color) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if g.status != StatusScoring {
		return ErrNotScoring
	}
	g.accepted[color] = true
	if g.accepted[Black] && g.accepted[White] {
		g.finish(g.Score().Winner(), EndScore)
	}
	return nil
}

// DeadStones returns the marked-dead intersections in board order.
func (g *Game) DeadStones() []Point {
	idx := make([]int, 0, len(g.dead))
	for i := range g.dead {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	out := make([]Point, len(idx))
	for k, i := range idx {
		out[k] = g.board.point(i)
	}
	return out
}

// RestoreScoring reapplies persisted scoring-phase state after Replay. The
// move log captures play; dead marks and acceptances are mutable agreement
// state stored alongside it.
func (g *Game) RestoreScoring(dead []Point, acceptedBlack, acceptedWhite bool) error {
	if g.status != StatusScoring {
		if len(dead) == 0 && !acceptedBlack && !acceptedWhite {
			return nil
		}
		return ErrNotScoring
	}
	g.dead = make(map[int]bool, len(dead))
	for _, p := range dead {
		if !g.board.inBounds(p) || g.board.cells[g.board.index(p)] == Empty {
			return fmt.Errorf("restore dead stone %v: %w", p, ErrNoStone)
		}
		g.dead[g.board.index(p)] = true
	}
	g.accepted = [3]bool{}
	if acceptedBlack {
		if err := g.Accept(Black); err != nil {
			return err
		}
	}
	if acceptedWhite {
		if err := g.Accept(White); err != nil {
			return err
		}
	}
	return nil
}

// Score is an area-scoring count: living stones plus surrounded empty points,
// with komi added to White.
type Score struct {
	Black          float64 `json:"black"`
	White          float64 `json:"white"`
	BlackStones    int     `json:"blackStones"`
	BlackTerritory int     `json:"blackTerritory"`
	WhiteStones    int     `json:"whiteStones"`
	WhiteTerritory int     `json:"whiteTerritory"`
	Komi           float64 `json:"komi"`
	// Ownership is row-major: which color each intersection counts for
	// (Empty for neutral points / dame).
	Ownership []Color `json:"ownership"`
}

// Winner returns the higher scorer, or Empty for a draw.
func (s Score) Winner() Color {
	switch {
	case s.Black > s.White:
		return Black
	case s.White > s.Black:
		return White
	}
	return Empty
}

// Score counts the current position under area rules, treating stones marked
// dead as removed. An empty region is territory only if every stone bordering
// it is one color; regions touching both colors (dame, seki) are neutral.
func (g *Game) Score() Score {
	b := g.board.clone()
	for i := range g.dead {
		b.cells[i] = Empty
	}
	s := Score{Komi: g.komi, Ownership: make([]Color, len(b.cells))}
	seen := make([]bool, len(b.cells))
	var nbuf [4]int
	for i, c := range b.cells {
		switch c {
		case Black:
			s.BlackStones++
			s.Ownership[i] = Black
			continue
		case White:
			s.WhiteStones++
			s.Ownership[i] = White
			continue
		}
		if seen[i] {
			continue
		}
		// Flood-fill the empty region containing i.
		region := []int{}
		var borders [3]bool
		stack := []int{i}
		seen[i] = true
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			region = append(region, cur)
			for _, n := range b.neighbors(cur, nbuf[:0]) {
				if b.cells[n] == Empty {
					if !seen[n] {
						seen[n] = true
						stack = append(stack, n)
					}
				} else {
					borders[b.cells[n]] = true
				}
			}
		}
		owner := Empty
		switch {
		case borders[Black] && !borders[White]:
			owner = Black
			s.BlackTerritory += len(region)
		case borders[White] && !borders[Black]:
			owner = White
			s.WhiteTerritory += len(region)
		}
		for _, r := range region {
			s.Ownership[r] = owner
		}
	}
	s.Black = float64(s.BlackStones + s.BlackTerritory)
	s.White = float64(s.WhiteStones+s.WhiteTerritory) + g.komi
	return s
}

// Result is the conventional result string ("B+R", "W+3.5", "Draw"), or ""
// while the game is still going.
func (g *Game) Result() string {
	if g.status != StatusFinished {
		return ""
	}
	if g.reason == EndResign {
		return colorLetter(g.winner) + "+R"
	}
	s := g.Score()
	if s.Winner() == Empty {
		return "Draw"
	}
	margin := s.Black - s.White
	if margin < 0 {
		margin = -margin
	}
	return colorLetter(s.Winner()) + "+" + strconv.FormatFloat(margin, 'f', -1, 64)
}

func colorLetter(c Color) string {
	if c == White {
		return "W"
	}
	return "B"
}
