package api

import (
	"strings"

	"gogame/internal/game"
	"gogame/internal/store"
)

// State is the public view of a game, identical for players and spectators.
// It is sent as the body of every successful API response and as every SSE
// event, so the client has exactly one shape to render.
type State struct {
	ID         string  `json:"id"`
	Size       int     `json:"size"`
	Komi       float64 `json:"komi"`
	Status     string  `json:"status"` // waiting | active | scoring | finished
	ToMove     string  `json:"toMove"`
	MoveNumber int     `json:"moveNumber"` // moves played so far; echo it back when moving
	// Version counts log entries, undos included, so unlike moveNumber it never
	// goes down: clients use it to discard out-of-order snapshots.
	Version   int                 `json:"version"`
	Board     []string            `json:"board"` // rows of '.', 'b', 'w'
	LastMove  *MoveView           `json:"lastMove"`
	Moves     []MoveView          `json:"moves"` // the game as it stands, oldest first
	Captures  ByColor[int]        `json:"captures"`
	Illegal   []game.IllegalPoint `json:"illegal"`
	Seats     ByColor[bool]       `json:"seats"`
	Names     ByColor[*string]    `json:"names"` // null when unnamed
	Dead      []game.Point        `json:"dead"`
	Accepted  ByColor[bool]       `json:"accepted"`
	Score     *ScoreView          `json:"score"`
	Winner    string              `json:"winner,omitempty"`
	Result    string              `json:"result,omitempty"`
	EndReason string              `json:"endReason,omitempty"`

	// Undo: who may ask right now, who has asked, and whether the latest
	// move's request was declined. Null when nobody.
	CanUndo      *string `json:"canUndo"`
	UndoRequest  *string `json:"undoRequest"`
	UndoDeclined bool    `json:"undoDeclined"`
}

type ByColor[T any] struct {
	Black T `json:"black"`
	White T `json:"white"`
}

type MoveView struct {
	Color string      `json:"color"`
	Kind  string      `json:"kind"`
	Point *game.Point `json:"point,omitempty"`
	// Stones this play captured, so a client can step back through the game
	// by applying moves without knowing the rules.
	Captured []game.Point `json:"captured,omitempty"`
}

type ScoreView struct {
	Black          float64  `json:"black"`
	White          float64  `json:"white"`
	BlackStones    int      `json:"blackStones"`
	BlackTerritory int      `json:"blackTerritory"`
	WhiteStones    int      `json:"whiteStones"`
	WhiteTerritory int      `json:"whiteTerritory"`
	Komi           float64  `json:"komi"`
	Ownership      []string `json:"ownership"` // rows of '.', 'b', 'w'
}

// status maps engine status plus seat occupancy onto the public lifecycle.
func status(g *game.Game, bothSeated bool) string {
	if !bothSeated && g.Status() == game.StatusActive {
		return "waiting"
	}
	return string(g.Status())
}

func buildState(rec *store.Record, g *game.Game) State {
	s := State{
		ID:         rec.ID,
		Size:       g.Size(),
		Komi:       g.Komi(),
		Status:     status(g, rec.BothSeated()),
		ToMove:     g.ToMove().String(),
		MoveNumber: g.MoveCount(),
		Version:    len(rec.Moves),
		Board:      rows(g.Board(), g.Size()),
		Captures:   ByColor[int]{Black: g.Captures(game.Black), White: g.Captures(game.White)},
		Illegal:    g.IllegalPoints(),
		Seats:      ByColor[bool]{Black: rec.BlackTokenHash != nil, White: rec.WhiteTokenHash != nil},
		Names:      ByColor[*string]{Black: nonEmpty(rec.BlackName), White: nonEmpty(rec.WhiteName)},
		Dead:       g.DeadStones(),
		Accepted:   ByColor[bool]{Black: g.Accepted(game.Black), White: g.Accepted(game.White)},

		CanUndo:      colorOrNil(g.CanRequestUndo()),
		UndoRequest:  colorOrNil(g.UndoRequestedBy()),
		UndoDeclined: g.UndoDeclined(),
	}
	if !rec.BothSeated() {
		s.CanUndo = nil
	}
	if s.Illegal == nil {
		s.Illegal = []game.IllegalPoint{}
	}
	log := g.Moves()
	s.Moves = make([]MoveView, len(log))
	for i, m := range log {
		s.Moves[i] = moveView(m)
	}
	if len(log) > 0 {
		last := s.Moves[len(log)-1]
		s.LastMove = &last
	}
	// Show the running count while scoring and the final count after a scored
	// finish; a resignation has no meaningful count.
	if g.Status() == game.StatusScoring || g.EndReason() == game.EndScore {
		sc := g.Score()
		s.Score = &ScoreView{
			Black: sc.Black, White: sc.White,
			BlackStones: sc.BlackStones, BlackTerritory: sc.BlackTerritory,
			WhiteStones: sc.WhiteStones, WhiteTerritory: sc.WhiteTerritory,
			Komi: sc.Komi, Ownership: rows(sc.Ownership, g.Size()),
		}
	}
	if g.Status() == game.StatusFinished {
		if g.Winner() != game.Empty {
			s.Winner = g.Winner().String()
		}
		s.Result = g.Result()
		s.EndReason = string(g.EndReason())
	}
	return s
}

func moveView(m game.Move) MoveView {
	mv := MoveView{Color: m.Color.String(), Kind: string(m.Kind), Captured: m.Captured}
	if m.Kind == game.KindPlay {
		p := m.Point
		mv.Point = &p
	}
	return mv
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func colorOrNil(c game.Color) *string {
	if c == game.Empty {
		return nil
	}
	s := c.String()
	return &s
}

func derived(g *game.Game, bothSeated bool) store.Derived {
	d := store.Derived{
		Status:        status(g, bothSeated),
		Dead:          g.DeadStones(),
		BlackAccepted: g.Accepted(game.Black),
		WhiteAccepted: g.Accepted(game.White),
		UndoDeclined:  g.UndoDeclined(),
	}
	if by := g.UndoRequestedBy(); by != game.Empty {
		d.UndoBy = by.String()
	}
	if g.Status() == game.StatusFinished {
		if g.Winner() != game.Empty {
			d.Winner = g.Winner().String()
		}
		d.Result = g.Result()
		d.EndReason = string(g.EndReason())
	}
	return d
}

func rows(cells []game.Color, size int) []string {
	out := make([]string, size)
	var b strings.Builder
	for y := range size {
		b.Reset()
		for x := range size {
			switch cells[y*size+x] {
			case game.Black:
				b.WriteByte('b')
			case game.White:
				b.WriteByte('w')
			default:
				b.WriteByte('.')
			}
		}
		out[y] = b.String()
	}
	return out
}
