package game

import (
	"math/rand/v2"
	"testing"
)

// TestRandomGamesInvariants plays many random games and checks, after every
// move, the invariants the rest of the system relies on:
//   - IllegalPoints agrees exactly with what Play accepts or rejects;
//   - no chain on the board is ever left without liberties;
//   - replaying the move log reproduces the final state.
func TestRandomGamesInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) // fixed seed: failures are reproducible
	const games, maxMoves = 200, 160

	for n := range games {
		g, _ := New(9, 7.5)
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
				continue
			}
			p := legal[rng.IntN(len(legal))]
			if err := g.Play(g.ToMove(), p); err != nil {
				t.Fatalf("game %d: %v not listed illegal but Play failed: %v", n, p, err)
			}
			assertAllChainsHaveLiberties(t, g)
		}

		replayed, err := Replay(9, 7.5, g.Moves())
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
