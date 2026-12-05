package game

import "fmt"

// Undo works by consent: after moving, a player may ask to take that move
// back; the opponent accepts or declines. Only your own latest play or pass
// can be taken back, and only before the opponent replies, so an undo never
// removes the opponent's move. One request per move: after a decline, the
// same move cannot be asked about again.
//
// The request itself is transient (it is restored with RestoreUndo, not
// logged). An accepted undo is logged as a KindUndo entry and the game is
// rebuilt from the remaining moves, which also drops the undone position from
// the superko history: replaying the same move afterwards stays legal.

// UndoRequestedBy is the player waiting for an answer, or Empty.
func (g *Game) UndoRequestedBy() Color { return g.undoBy }

// UndoDeclined reports whether the latest move's undo request was declined.
func (g *Game) UndoDeclined() bool { return g.undoDeclined }

// CanRequestUndo is the player who may ask for an undo right now, or Empty.
func (g *Game) CanRequestUndo() Color {
	last, ok := g.LastMove()
	if !ok || g.undoTarget(last.Color) != nil || g.undoBy != Empty || g.undoDeclined {
		return Empty
	}
	return last.Color
}

// RequestUndo asks the opponent to take back color's latest move.
func (g *Game) RequestUndo(color Color) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if err := g.undoTarget(color); err != nil {
		return err
	}
	if g.undoBy != Empty {
		return ErrUndoPending
	}
	if g.undoDeclined {
		return ErrUndoDeclined
	}
	g.undoBy = color
	return nil
}

// AcceptUndo is the opponent's agreement. It takes the move back and returns
// the log entry to persist.
func (g *Game) AcceptUndo(color Color) (Move, error) {
	if err := g.answerable(color); err != nil {
		return Move{}, err
	}
	requester := g.undoBy
	if err := g.undo(requester); err != nil {
		return Move{}, err
	}
	return Move{Color: requester, Kind: KindUndo}, nil
}

// DeclineUndo refuses the request; play continues as if it was never made.
func (g *Game) DeclineUndo(color Color) error {
	if err := g.answerable(color); err != nil {
		return err
	}
	g.undoBy = Empty
	g.undoDeclined = true
	return nil
}

// RestoreUndo reapplies the request state stored beside the move log.
func (g *Game) RestoreUndo(requestedBy Color, declined bool) error {
	if requestedBy != Empty && g.undoTarget(requestedBy) != nil {
		return fmt.Errorf("stored undo request by %s does not fit the position", requestedBy)
	}
	g.undoBy = requestedBy
	g.undoDeclined = declined
	return nil
}

// undoTarget reports whether color's latest move can be taken back.
func (g *Game) undoTarget(color Color) error {
	if g.status != StatusActive {
		return ErrNotActive
	}
	last, ok := g.LastMove()
	if !ok || last.Color != color || (last.Kind != KindPlay && last.Kind != KindPass) {
		return ErrNothingToUndo
	}
	return nil
}

func (g *Game) answerable(color Color) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if g.undoBy == Empty || g.undoBy != color.Opponent() {
		return ErrNoUndoRequest
	}
	return nil
}

// undo removes color's latest move by replaying everything before it. Replays
// are microseconds, and rebuilding keeps captures, passes and the superko
// history exact without any reverse bookkeeping.
func (g *Game) undo(color Color) error {
	if err := g.undoTarget(color); err != nil {
		return err
	}
	prev, err := Replay(g.board.size, g.komi, g.moves[:len(g.moves)-1])
	if err != nil {
		return err
	}
	*g = *prev
	return nil
}
