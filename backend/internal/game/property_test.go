package game

import (
	"math/rand/v2"
	"testing"
)

// TestRandomGamesInvariants plays many random games and checks, after every
// move, the invariants the rest of the system relies on:
//   - IllegalPoints agrees exactly with what Play accepts or rejects;
//   - no chain on the board is ever left without liberties;
//   - replaying the move log reproduces the final state, including undos;
//   - applying each move's stones and Captured list (what a client does to
//     step through a game) reproduces the board.
func TestRandomGamesInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) // fixed seed: failures are reproducible
	const games, maxMoves = 200, 160

	for n := range games {
		g, _ := New(9, 7.5)
		var log []Move // what storage would hold, undo entries included
		for range maxMoves {
			if g.Status() != StatusActive {
				break
			}
			illegal := map[Point]bool{}
			for _, ip := range g.IllegalPoints() {
				illegal[ip.Point] = true
			}
			var legal []Point
			for i, c := range g.Board() {
				p := g.board.point(i)
				if c == Empty && !illegal[p] {
					legal = append(legal, p)
				}
			}
			// Every reported-illegal point must really be rejected.
			for p := range illegal {
				if _, _, err := g.check(g.ToMove(), p); err == nil {
					t.Fatalf("game %d: %v listed illegal but check accepts it", n, p)
				}
			}
			if len(legal) == 0 || rng.IntN(40) == 0 {
				if err := g.Pass(g.ToMove()); err != nil {
					t.Fatalf("game %d: pass: %v", n, err)
				}
				last, _ := g.LastMove()
				log = append(log, last)
				continue
			}
			p := legal[rng.IntN(len(legal))]
			if err := g.Play(g.ToMove(), p); err != nil {
				t.Fatalf("game %d: %v not listed illegal but Play failed: %v", n, p, err)
			}
			assertAllChainsHaveLiberties(t, g)
			last, _ := g.LastMove()
			log = append(log, last)

			if rng.IntN(10) == 0 { // take it back now and then
				if err := g.RequestUndo(last.Color); err != nil {
					t.Fatalf("game %d: request undo: %v", n, err)
				}
				m, err := g.AcceptUndo(last.Color.Opponent())
				if err != nil {
					t.Fatalf("game %d: accept undo: %v", n, err)
				}
				log = append(log, m)
			}
		}

		cells := make([]Color, 81)
		for _, m := range g.Moves() {
			if m.Kind != KindPlay {
				continue
			}
			cells[m.Point.Y*9+m.Point.X] = m.Color
			for _, p := range m.Captured {
				cells[p.Y*9+p.X] = Empty
			}
		}
		if string(colorsKey(cells)) != string(colorsKey(g.Board())) {
			t.Fatalf("game %d: stepping through moves and captures diverged from the board", n)
		}

		replayed, err := Replay(9, 7.5, log)
		if err != nil {
			t.Fatalf("game %d: replay: %v", n, err)
		}
		if replayed.board.key() != g.board.key() || replayed.Status() != g.Status() ||
			replayed.Captures(Black) != g.Captures(Black) || replayed.Captures(White) != g.Captures(White) {
			t.Fatalf("game %d: replay diverged", n)
		}
	}
}

func assertAllChainsHaveLiberties(t *testing.T, g *Game) {
	t.Helper()
	for i, c := range g.board.cells {
		if c == Empty {
			continue
		}
		if _, libs := g.board.group(i); libs == 0 {
			t.Fatalf("chain at %v has no liberties after a move", g.board.point(i))
		}
	}
}

func colorsKey(cells []Color) []byte {
	out := make([]byte, len(cells))
	for i, c := range cells {
		out[i] = byte('0' + c)
	}
	return out
}
