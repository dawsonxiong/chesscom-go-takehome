package game

import (
	"errors"
	"testing"
)

func toScoring(t *testing.T, g *Game) {
	t.Helper()
	first := g.ToMove()
	if err := g.Pass(first); err != nil {
		t.Fatal(err)
	}
	if err := g.Pass(first.Opponent()); err != nil {
		t.Fatal(err)
	}
}

func TestAreaScoring(t *testing.T) {
	tests := []struct {
		name         string
		diagram      []string
		dead         []Point
		black, white float64 // includes komi 0.5
	}{
		{
			name: "walls split the board",
			diagram: []string{
				". X O . .",
				". X O . .",
				". X O . .",
				". X O . .",
				". X O . .",
			},
			black: 10, white: 15.5,
		},
		{
			name: "shared liberties are neutral (dame)",
			diagram: []string{
				". X . O .",
				". X . O .",
				". X . O .",
				". X . O .",
				". X . O .",
			},
			black: 10, white: 10.5,
		},
		{
			name: "unremoved invader spoils territory",
			diagram: []string{
				". X O . .",
				". X O . .",
				". X O X .",
				". X O . .",
				". X O . .",
			},
			black: 11, white: 5.5,
		},
		{
			name: "invader marked dead",
			diagram: []string{
				". X O . .",
				". X O . .",
				". X O X .",
				". X O . .",
				". X O . .",
			},
			dead:  []Point{{3, 2}},
			black: 10, white: 15.5,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := fromDiagram(t, Black, tt.diagram...)
			toScoring(t, g)
			for _, p := range tt.dead {
				if err := g.ToggleDead(Black, p); err != nil {
					t.Fatal(err)
				}
			}
			s := g.Score()
			if s.Black != tt.black || s.White != tt.white {
				t.Fatalf("score B=%v W=%v, want B=%v W=%v", s.Black, s.White, tt.black, tt.white)
			}
		})
	}
}

func TestDeadStoneTogglingAndAcceptance(t *testing.T) {
	g := fromDiagram(t, Black,
		". X O . .",
		". X O . .",
		". X O X X",
		". X O . .",
		". X O . .",
	)
	toScoring(t, g)

	// Toggling one stone marks its whole chain.
	if err := g.ToggleDead(White, Point{3, 2}); err != nil {
		t.Fatal(err)
	}
	if got := g.DeadStones(); len(got) != 2 {
		t.Fatalf("dead stones = %v, want the 2-stone chain", got)
	}

	// Any change withdraws earlier acceptance.
	if err := g.Accept(Black); err != nil {
		t.Fatal(err)
	}
	if err := g.ToggleDead(White, Point{4, 2}); err != nil { // un-mark
		t.Fatal(err)
	}
	if g.Accepted(Black) {
		t.Fatal("toggle must clear acceptance")
	}
	if err := g.ToggleDead(White, Point{4, 2}); err != nil { // re-mark
		t.Fatal(err)
	}

	if err := g.ToggleDead(Black, Point{0, 0}); !errors.Is(err, ErrNoStone) {
		t.Fatalf("toggle empty: err = %v, want ErrNoStone", err)
	}

	if err := g.Accept(Black); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusScoring {
		t.Fatal("one acceptance must not finish the game")
	}
	if err := g.Accept(White); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusFinished || g.EndReason() != EndScore {
		t.Fatalf("status=%s reason=%s, want finished by score", g.Status(), g.EndReason())
	}
	if g.Winner() != White || g.Result() != "W+5.5" {
		t.Fatalf("winner=%s result=%q, want W+5.5", g.Winner(), g.Result())
	}
}

func TestRestoreScoring(t *testing.T) {
	g := fromDiagram(t, Black,
		". X O . .",
		". X O . .",
		". X O X .",
		". X O . .",
		". X O . .",
	)
	toScoring(t, g)
	if err := g.RestoreScoring([]Point{{3, 2}}, true, false); err != nil {
		t.Fatal(err)
	}
	if !g.Accepted(Black) || g.Accepted(White) || len(g.DeadStones()) != 1 {
		t.Fatal("restored state mismatch")
	}
	if err := g.RestoreScoring([]Point{{3, 2}}, true, true); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusFinished || g.Result() != "W+5.5" {
		t.Fatalf("status=%s result=%q", g.Status(), g.Result())
	}
}

func TestRestoreScoringRejectsEmptyPoint(t *testing.T) {
	g, _ := New(9, 7.5)
	toScoring(t, g)
	if err := g.RestoreScoring([]Point{{0, 0}}, false, false); !errors.Is(err, ErrNoStone) {
		t.Fatalf("err = %v, want ErrNoStone", err)
	}
}
