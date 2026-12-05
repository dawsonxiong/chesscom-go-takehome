package game

import (
	"errors"
	"testing"
)

// captureGame: Black captures the White stone at (1,0) by surrounding it
// at (0,0), (2,0) and finally (1,1).
func captureGame(t *testing.T) *Game {
	t.Helper()
	g, _ := New(5, 7.5)
	mustPlay(t, g, Black, 0, 0)
	mustPlay(t, g, White, 1, 0)
	mustPlay(t, g, Black, 2, 0)
	mustPlay(t, g, White, 4, 4)
	mustPlay(t, g, Black, 1, 1) // captures (1,0)
	return g
}

func TestPlayRecordsCapturedStones(t *testing.T) {
	g := captureGame(t)
	last, _ := g.LastMove()
	if len(last.Captured) != 1 || last.Captured[0] != (Point{1, 0}) {
		t.Fatalf("captured = %v, want [(1,0)]", last.Captured)
	}
	if first := g.Moves()[0]; first.Captured != nil {
		t.Fatalf("a quiet move recorded captures: %v", first.Captured)
	}
}

func TestUndoAcceptedRestoresPosition(t *testing.T) {
	g := captureGame(t)
	before, _ := Replay(5, 7.5, g.Moves()[:4])

	if got := g.CanRequestUndo(); got != Black {
		t.Fatalf("CanRequestUndo = %v, want black", got)
	}
	if err := g.RequestUndo(Black); err != nil {
		t.Fatal(err)
	}
	if _, err := g.AcceptUndo(Black); !errors.Is(err, ErrNoUndoRequest) {
		t.Fatalf("requester accepting own request: %v, want ErrNoUndoRequest", err)
	}
	logged, err := g.AcceptUndo(White)
	if err != nil {
		t.Fatal(err)
	}
	if logged.Color != Black || logged.Kind != KindUndo {
		t.Fatalf("logged %+v", logged)
	}
	if g.board.key() != before.board.key() || g.Captures(Black) != 0 || g.ToMove() != Black || g.MoveCount() != 4 {
		t.Fatalf("undo did not restore the position before the capture")
	}
	if g.UndoRequestedBy() != Empty {
		t.Fatal("request still open after accepting")
	}
}

// Without rebuilding the superko history, the undone position would still
// count as "seen" and replaying the same move would be rejected as ko.
func TestUndoForgetsThePosition(t *testing.T) {
	g := captureGame(t)
	_ = g.RequestUndo(Black)
	if _, err := g.AcceptUndo(White); err != nil {
		t.Fatal(err)
	}
	mustPlay(t, g, Black, 1, 1)
}

func TestUndoOnlyYourOwnLatestMove(t *testing.T) {
	g, _ := New(5, 7.5)
	if err := g.RequestUndo(Black); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("empty game: %v", err)
	}
	mustPlay(t, g, Black, 2, 2)
	mustPlay(t, g, White, 3, 3)
	if err := g.RequestUndo(Black); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("after the opponent replied: %v", err)
	}
	if err := g.RequestUndo(White); err != nil {
		t.Fatal(err)
	}
	if err := g.RequestUndo(White); !errors.Is(err, ErrUndoPending) {
		t.Fatalf("second request: %v", err)
	}
	if g.CanRequestUndo() != Empty {
		t.Fatal("CanRequestUndo while a request is open")
	}
}

func TestUndoDeclinedOncePerMove(t *testing.T) {
	g, _ := New(5, 7.5)
	mustPlay(t, g, Black, 2, 2)
	_ = g.RequestUndo(Black)
	if err := g.DeclineUndo(White); err != nil {
		t.Fatal(err)
	}
	if err := g.RequestUndo(Black); !errors.Is(err, ErrUndoDeclined) {
		t.Fatalf("asking again: %v", err)
	}
	if !g.UndoDeclined() || g.MoveCount() != 1 {
		t.Fatal("decline should keep the move and remember the answer")
	}
	mustPlay(t, g, White, 3, 3)
	if g.UndoDeclined() || g.CanRequestUndo() != White {
		t.Fatal("a new move should reset the decline and allow its own request")
	}
}

func TestPlayingOnAnswersTheRequest(t *testing.T) {
	g, _ := New(5, 7.5)
	mustPlay(t, g, Black, 2, 2)
	_ = g.RequestUndo(Black)
	mustPlay(t, g, White, 3, 3)
	if g.UndoRequestedBy() != Empty {
		t.Fatal("request survived the opponent's move")
	}
	if _, err := g.AcceptUndo(White); !errors.Is(err, ErrNoUndoRequest) {
		t.Fatalf("accepting a lapsed request: %v", err)
	}
}

func TestUndoAPass(t *testing.T) {
	g, _ := New(5, 7.5)
	mustPlay(t, g, Black, 2, 2)
	_ = g.Pass(White)
	_ = g.RequestUndo(White)
	if _, err := g.AcceptUndo(Black); err != nil {
		t.Fatal(err)
	}
	// The pass is gone, so one more pass each does not reach scoring early.
	_ = g.Pass(White)
	if g.Status() != StatusActive {
		t.Fatal("a single pass after undoing a pass entered scoring")
	}
}

func TestNoUndoOutsidePlay(t *testing.T) {
	g, _ := New(5, 7.5)
	_ = g.Pass(Black)
	_ = g.Pass(White)
	if err := g.RequestUndo(White); !errors.Is(err, ErrNotActive) {
		t.Fatalf("during scoring: %v", err)
	}
}

func TestReplayWithUndo(t *testing.T) {
	g := captureGame(t)
	log := g.Moves()
	_ = g.RequestUndo(Black)
	m, _ := g.AcceptUndo(White)
	log = append(log, m)
	mustPlay(t, g, Black, 3, 3)
	last, _ := g.LastMove()
	log = append(log, last)

	replayed, err := Replay(5, 7.5, log)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.board.key() != g.board.key() || replayed.MoveCount() != g.MoveCount() {
		t.Fatal("replaying a log with an undo diverged from the live game")
	}
	if err := replayed.RestoreUndo(White, false); err == nil {
		t.Fatal("restored a request by a player whose move is not last")
	}
}
