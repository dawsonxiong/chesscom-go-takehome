package game

import (
	"errors"
	"strings"
	"testing"
)

// fromDiagram builds a game from an ASCII position: X = black, O = white,
// . = empty; spaces are ignored. The position is treated as the start of the
// game (it becomes the only entry in the superko history).
func fromDiagram(t *testing.T, toMove Color, rows ...string) *Game {
	t.Helper()
	g, err := New(len(rows), 0.5)
	if err != nil {
		t.Fatal(err)
	}
	for y, row := range rows {
		row = strings.ReplaceAll(row, " ", "")
		if len(row) != len(rows) {
			t.Fatalf("row %d has %d cells, want %d", y, len(row), len(rows))
		}
		for x, ch := range row {
			var c Color
			switch ch {
			case 'X':
				c = Black
			case 'O':
				c = White
			case '.':
				c = Empty
			default:
				t.Fatalf("bad diagram char %q", ch)
			}
			g.board.cells[g.board.index(Point{x, y})] = c
		}
	}
	g.history = map[string]struct{}{g.board.key(): {}}
	g.toMove = toMove
	return g
}

func mustPlay(t *testing.T, g *Game, c Color, x, y int) {
	t.Helper()
	if err := g.Play(c, Point{x, y}); err != nil {
		t.Fatalf("%s at (%d,%d): unexpected error: %v", c, x, y, err)
	}
}

func TestCaptures(t *testing.T) {
	tests := []struct {
		name     string
		diagram  []string
		play     Point
		captured []Point
	}{
		{
			name: "single stone in the centre",
			diagram: []string{
				". . . . .",
				". . X . .",
				". X O X .",
				". . . . .",
				". . . . .",
			},
			play:     Point{2, 3},
			captured: []Point{{2, 2}},
		},
		{
			name: "corner stone",
			diagram: []string{
				"O X . . .",
				". . . . .",
				". . . . .",
				". . . . .",
				". . . . .",
			},
			play:     Point{0, 1},
			captured: []Point{{0, 0}},
		},
		{
			name: "two-stone chain on the edge",
			diagram: []string{
				". O O X .",
				". X X . .",
				". . . . .",
				". . . . .",
				". . . . .",
			},
			play:     Point{0, 0},
			captured: []Point{{1, 0}, {2, 0}},
		},
		{
			name: "two separate chains at once",
			diagram: []string{
				". O X . .",
				"O X . . .",
				"X . . . .",
				". . . . .",
				". . . . .",
			},
			play:     Point{0, 0},
			captured: []Point{{1, 0}, {0, 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := fromDiagram(t, Black, tt.diagram...)
			mustPlay(t, g, Black, tt.play.X, tt.play.Y)
			for _, p := range tt.captured {
				if got := g.At(p); got != Empty {
					t.Errorf("%v should be captured, found %s", p, got)
				}
			}
			if got := g.Captures(Black); got != len(tt.captured) {
				t.Errorf("black captures = %d, want %d", got, len(tt.captured))
			}
			if got := g.At(tt.play); got != Black {
				t.Errorf("played stone missing at %v", tt.play)
			}
		})
	}
}

func TestIllegalMoves(t *testing.T) {
	tests := []struct {
		name    string
		diagram []string
		color   Color
		play    Point
		want    error
	}{
		{
			name:    "single-stone suicide",
			diagram: []string{". O . . .", "O . . . .", ". . . . .", ". . . . .", ". . . . ."},
			color:   Black, play: Point{0, 0}, want: ErrSuicide,
		},
		{
			name:    "filling own last liberty",
			diagram: []string{"X . O . .", "O O . . .", ". . . . .", ". . . . .", ". . . . ."},
			color:   Black, play: Point{1, 0}, want: ErrSuicide,
		},
		{
			name:    "occupied point",
			diagram: []string{"X . . . .", ". . . . .", ". . . . .", ". . . . .", ". . . . ."},
			color:   Black, play: Point{0, 0}, want: ErrOccupied,
		},
		{
			name:    "off the board",
			diagram: []string{". . . . .", ". . . . .", ". . . . .", ". . . . .", ". . . . ."},
			color:   Black, play: Point{5, 0}, want: ErrOutOfBounds,
		},
		{
			name:    "out of turn",
			diagram: []string{". . . . .", ". . . . .", ". . . . .", ". . . . .", ". . . . ."},
			color:   White, play: Point{2, 2}, want: ErrNotYourTurn,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := fromDiagram(t, Black, tt.diagram...)
			before := g.Board()
			err := g.Play(tt.color, tt.play)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if g.MoveCount() != 0 || g.ToMove() != Black {
				t.Error("illegal move must not change turn or log")
			}
			for i, c := range g.Board() {
				if c != before[i] {
					t.Fatal("illegal move must not change the board")
				}
			}
		})
	}
}

func TestCaptureThatLooksLikeSuicideIsLegal(t *testing.T) {
	// Black's stone at (0,0) has no liberties of its own, but it removes the
	// last liberty of both white stones, so it captures and lives.
	g := fromDiagram(t, Black,
		". O X . .",
		"O X . . .",
		"X . . . .",
		". . . . .",
		". . . . .",
	)
	for _, ip := range g.IllegalPoints() {
		if ip.Point == (Point{0, 0}) {
			t.Fatalf("(0,0) reported illegal (%s)", ip.Reason)
		}
	}
	mustPlay(t, g, Black, 0, 0)
}

func TestSimpleKo(t *testing.T) {
	g := fromDiagram(t, Black,
		". X O . .",
		"X O . O .",
		". X O . .",
		". . . . .",
		". . . . .",
	)
	mustPlay(t, g, Black, 2, 1) // captures (1,1)

	// White may not immediately retake.
	if err := g.Play(White, Point{1, 1}); !errors.Is(err, ErrKo) {
		t.Fatalf("immediate recapture: err = %v, want ErrKo", err)
	}
	if !containsIllegal(g.IllegalPoints(), Point{1, 1}, ReasonKo) {
		t.Error("ko point not listed in IllegalPoints")
	}

	// After an exchange elsewhere the ko may be retaken.
	mustPlay(t, g, White, 4, 4)
	mustPlay(t, g, Black, 4, 3)
	mustPlay(t, g, White, 1, 1)
	if g.Captures(White) != 1 {
		t.Errorf("white captures = %d, want 1", g.Captures(White))
	}
}

func TestSnapbackIsLegal(t *testing.T) {
	// Black throws in at (0,0); White captures it at (1,0); Black plays (0,0)
	// again and captures three stones. The recapture takes more than one stone
	// so it is not a ko.
	g := fromDiagram(t, Black,
		". . X . .",
		"O O X . .",
		"X X . . .",
		". . . . .",
		". . . . .",
	)
	mustPlay(t, g, Black, 0, 0)
	mustPlay(t, g, White, 1, 0)
	if g.At(Point{0, 0}) != Empty {
		t.Fatal("throw-in stone should have been captured")
	}
	mustPlay(t, g, Black, 0, 0)
	if g.Captures(Black) != 3 {
		t.Errorf("black captures = %d, want 3", g.Captures(Black))
	}
}

func TestPositionalSuperko(t *testing.T) {
	// Two independent kos. K1 (top-left) is ready for Black to take; K2
	// (bottom-right) is ready for White to take. The sequence below returns
	// the whole board to its starting position after four moves. Simple ko
	// would allow the final move; positional superko must reject it.
	g := fromDiagram(t, Black,
		". X O . . . . . .",
		"X O . O . . . . .",
		". X O . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . X O .",
		". . . . . X . X O",
		". . . . . . X O .",
		". . . . . . . . .",
	)
	mustPlay(t, g, Black, 2, 1) // take K1
	mustPlay(t, g, White, 6, 6) // take K2
	if err := g.Pass(Black); err != nil {
		t.Fatal(err)
	}
	mustPlay(t, g, White, 1, 1) // retake K1 — new position, legal

	err := g.Play(Black, Point{7, 6}) // retake K2 — recreates the start
	if !errors.Is(err, ErrKo) {
		t.Fatalf("err = %v, want ErrKo (superko)", err)
	}
	if !containsIllegal(g.IllegalPoints(), Point{7, 6}, ReasonKo) {
		t.Error("superko point not listed in IllegalPoints")
	}
}

func TestIllegalPointsReportsSuicide(t *testing.T) {
	g := fromDiagram(t, Black,
		". O . . .",
		"O . . . .",
		". . . . .",
		". . . . .",
		". . . . .",
	)
	got := g.IllegalPoints()
	if len(got) != 1 || !containsIllegal(got, Point{0, 0}, ReasonSuicide) {
		t.Fatalf("IllegalPoints = %+v, want only (0,0) suicide", got)
	}
}

func TestPassingAndResume(t *testing.T) {
	g, _ := New(9, 7.5)
	if err := g.Pass(Black); err != nil {
		t.Fatal(err)
	}
	mustPlay(t, g, White, 4, 4) // a play resets the pass count
	if err := g.Pass(Black); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusActive {
		t.Fatal("non-consecutive passes must not end play")
	}
	if err := g.Pass(White); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusScoring {
		t.Fatalf("status = %s, want scoring", g.Status())
	}
	if err := g.Play(Black, Point{0, 0}); !errors.Is(err, ErrNotActive) {
		t.Fatalf("play during scoring: err = %v, want ErrNotActive", err)
	}
	if g.IllegalPoints() != nil {
		t.Error("no illegal points outside active play")
	}

	if err := g.ToggleDead(Black, Point{4, 4}); err != nil {
		t.Fatal(err)
	}
	if err := g.Resume(White); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusActive || len(g.DeadStones()) != 0 {
		t.Fatal("resume must return to play and clear dead marks")
	}
	if g.ToMove() != Black {
		t.Errorf("to move after resume = %s, want black", g.ToMove())
	}
	mustPlay(t, g, Black, 0, 0)
}

func TestResign(t *testing.T) {
	g, _ := New(9, 7.5)
	mustPlay(t, g, Black, 2, 2)
	// Either player may resign, even off-turn.
	if err := g.Resign(Black); err != nil {
		t.Fatal(err)
	}
	if g.Status() != StatusFinished || g.Winner() != White || g.Result() != "W+R" {
		t.Fatalf("got status=%s winner=%s result=%q", g.Status(), g.Winner(), g.Result())
	}
	if err := g.Play(White, Point{3, 3}); !errors.Is(err, ErrNotActive) {
		t.Fatalf("play after resign: err = %v, want ErrNotActive", err)
	}
	if err := g.Resign(White); !errors.Is(err, ErrNotActive) {
		t.Fatalf("resign after finish: err = %v, want ErrNotActive", err)
	}
}

func TestReplayMatchesLivePlay(t *testing.T) {
	live, _ := New(9, 7.5)
	seq := []Point{{2, 2}, {3, 2}, {6, 6}, {2, 3}, {6, 5}, {1, 2}, {5, 5}, {2, 1}}
	c := Black
	for _, p := range seq {
		mustPlay(t, live, c, p.X, p.Y)
		c = c.Opponent()
	}
	// Black's (2,2) is now surrounded by white and captured.
	if live.At(Point{2, 2}) != Empty {
		t.Fatal("expected (2,2) to be captured in the sequence")
	}

	replayed, err := Replay(9, 7.5, live.Moves())
	if err != nil {
		t.Fatal(err)
	}
	if replayed.ToMove() != live.ToMove() || replayed.Captures(White) != live.Captures(White) {
		t.Fatal("replay diverged from live play")
	}
	for i, c := range live.Board() {
		if replayed.Board()[i] != c {
			t.Fatal("replayed board differs")
		}
	}
}

func TestReplayRejectsIllegalLog(t *testing.T) {
	_, err := Replay(9, 7.5, []Move{
		{Color: Black, Kind: KindPlay, Point: Point{0, 0}},
		{Color: Black, Kind: KindPlay, Point: Point{1, 1}},
	})
	if !errors.Is(err, ErrNotYourTurn) {
		t.Fatalf("err = %v, want ErrNotYourTurn", err)
	}
}

func containsIllegal(list []IllegalPoint, p Point, r IllegalReason) bool {
	for _, ip := range list {
		if ip.Point == p && ip.Reason == r {
			return true
		}
	}
	return false
}
