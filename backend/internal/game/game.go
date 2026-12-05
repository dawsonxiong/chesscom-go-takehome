package game

import (
	"errors"
	"fmt"
)

// Status is the lifecycle phase of a game.
//
//	active ──pass,pass──▶ scoring ──both accept──▶ finished
//	   ▲                     │
//	   └──────resume─────────┘        (resign from active or scoring ▶ finished)
//
// While active, a player may ask to take back their latest move; it is undone
// only if the opponent agrees (see undo.go).
type Status string

const (
	StatusActive   Status = "active"
	StatusScoring  Status = "scoring"
	StatusFinished Status = "finished"
)

// MoveKind distinguishes the entries of the move log.
type MoveKind string

const (
	KindPlay   MoveKind = "play"
	KindPass   MoveKind = "pass"
	KindResign MoveKind = "resign"
	// KindResume leaves the scoring phase and returns to play. It lives in the
	// move log because it changes how subsequent moves replay.
	KindResume MoveKind = "resume"
	// KindUndo takes back the previous move with the opponent's consent. Like
	// resume it is logged so that replay reproduces it; it never appears in
	// Moves(), which is the game as it now stands.
	KindUndo MoveKind = "undo"
)

// Move is one entry in the game's log. Point is only meaningful for KindPlay.
// Captured is filled in by the engine (it is derived, never stored): the
// stones a play removed, so a client can step through the game without
// knowing the rules.
type Move struct {
	Color    Color    `json:"color"`
	Kind     MoveKind `json:"kind"`
	Point    Point    `json:"point"`
	Captured []Point  `json:"captured,omitempty"`
}

// Rule violations. Callers match them with errors.Is.
var (
	ErrNotActive   = errors.New("game is not in play")
	ErrNotScoring  = errors.New("game is not in the scoring phase")
	ErrNotYourTurn = errors.New("not your turn")
	ErrOutOfBounds = errors.New("point is off the board")
	ErrOccupied    = errors.New("point is occupied")
	ErrSuicide     = errors.New("move would be suicide")
	ErrKo          = errors.New("move would repeat a previous position (ko)")
	ErrNoStone     = errors.New("no stone at that point")
	ErrBadColor    = errors.New("invalid color")

	ErrNothingToUndo = errors.New("you have no move to take back")
	ErrUndoPending   = errors.New("an undo request is already waiting for an answer")
	ErrUndoDeclined  = errors.New("your opponent declined to undo this move")
	ErrNoUndoRequest = errors.New("there is no undo request to answer")
)

// EndReason records how a finished game ended.
type EndReason string

const (
	EndNone   EndReason = ""
	EndScore  EndReason = "score"
	EndResign EndReason = "resign"
)

// Game is the full rules state of one game. The zero value is not usable;
// construct with New or Replay.
type Game struct {
	komi     float64
	board    board
	toMove   Color
	status   Status
	captures [3]int // indexed by Color: stones captured *by* that color
	history  map[string]struct{}
	moves    []Move // the game as it stands: undone moves are removed
	passes   int    // consecutive passes

	// Undo request state (see undo.go). Cleared by any move.
	undoBy       Color // the player asking to take back their move, or Empty
	undoDeclined bool  // the request for the current last move was declined

	// Scoring-phase state.
	dead     map[int]bool
	accepted [3]bool

	// Result.
	winner Color
	reason EndReason
}

const (
	MinSize = 2
	MaxSize = 25
)

// New starts an empty game. Black moves first.
func New(size int, komi float64) (*Game, error) {
	if size < MinSize || size > MaxSize {
		return nil, fmt.Errorf("board size %d out of range %d–%d", size, MinSize, MaxSize)
	}
	g := &Game{
		komi:    komi,
		board:   newBoard(size),
		toMove:  Black,
		status:  StatusActive,
		history: make(map[string]struct{}),
		dead:    make(map[int]bool),
	}
	g.history[g.board.key()] = struct{}{}
	return g, nil
}

// Replay rebuilds a game from its move log. The log is the source of truth in
// storage, so this is how every request reconstructs state.
func Replay(size int, komi float64, moves []Move) (*Game, error) {
	g, err := New(size, komi)
	if err != nil {
		return nil, err
	}
	for i, m := range moves {
		if err := g.Apply(m); err != nil {
			return nil, fmt.Errorf("replay move %d (%s %s): %w", i+1, m.Color, m.Kind, err)
		}
	}
	return g, nil
}

// Apply dispatches a logged move to the matching action.
func (g *Game) Apply(m Move) error {
	switch m.Kind {
	case KindPlay:
		return g.Play(m.Color, m.Point)
	case KindPass:
		return g.Pass(m.Color)
	case KindResign:
		return g.Resign(m.Color)
	case KindResume:
		return g.Resume(m.Color)
	case KindUndo:
		return g.undo(m.Color)
	}
	return fmt.Errorf("unknown move kind %q", m.Kind)
}

// Accessors. Slices are copies; callers cannot mutate engine state.

func (g *Game) Size() int            { return g.board.size }
func (g *Game) Komi() float64        { return g.komi }
func (g *Game) ToMove() Color        { return g.toMove }
func (g *Game) Status() Status       { return g.status }
func (g *Game) Captures(c Color) int { return g.captures[c] }
func (g *Game) MoveCount() int       { return len(g.moves) }
func (g *Game) Winner() Color        { return g.winner }
func (g *Game) EndReason() EndReason { return g.reason }
func (g *Game) Accepted(c Color) bool {
	return g.accepted[c]
}

func (g *Game) Moves() []Move {
	out := make([]Move, len(g.moves))
	for i, m := range g.moves {
		m.Captured = append([]Point(nil), m.Captured...)
		out[i] = m
	}
	return out
}

// LastMove returns the most recent log entry, if any.
func (g *Game) LastMove() (Move, bool) {
	if len(g.moves) == 0 {
		return Move{}, false
	}
	return g.moves[len(g.moves)-1], true
}

// Board returns a row-major copy of the intersections.
func (g *Game) Board() []Color {
	out := make([]Color, len(g.board.cells))
	copy(out, g.board.cells)
	return out
}

// At returns the stone at p, or Empty if p is off the board.
func (g *Game) At(p Point) Color {
	if !g.board.inBounds(p) {
		return Empty
	}
	return g.board.cells[g.board.index(p)]
}

func (g *Game) checkTurn(c Color) error {
	if c != Black && c != White {
		return ErrBadColor
	}
	if g.status != StatusActive {
		return ErrNotActive
	}
	if c != g.toMove {
		return ErrNotYourTurn
	}
	return nil
}

// check runs the full legality pipeline for color at p and returns the board
// that would result. It is shared by Play and IllegalPoints so that what the
// UI shows as illegal and what the server rejects can never disagree.
func (g *Game) check(color Color, p Point) (board, int, error) {
	if !g.board.inBounds(p) {
		return board{}, 0, ErrOutOfBounds
	}
	i := g.board.index(p)
	if g.board.cells[i] != Empty {
		return board{}, 0, ErrOccupied
	}
	next, captured := g.board.place(i, color)
	if _, libs := next.group(i); libs == 0 {
		return board{}, 0, ErrSuicide
	}
	if _, seen := g.history[next.key()]; seen {
		return board{}, 0, ErrKo
	}
	return next, captured, nil
}

// Play places a stone for color at p.
func (g *Game) Play(color Color, p Point) error {
	if err := g.checkTurn(color); err != nil {
		return err
	}
	next, captured, err := g.check(color, p)
	if err != nil {
		return err
	}
	var removed []Point
	if captured > 0 {
		for i, c := range g.board.cells {
			if c == color.Opponent() && next.cells[i] == Empty {
				removed = append(removed, g.board.point(i))
			}
		}
	}
	g.board = next
	g.captures[color] += captured
	g.history[next.key()] = struct{}{}
	g.record(Move{Color: color, Kind: KindPlay, Point: p, Captured: removed})
	g.passes = 0
	g.toMove = color.Opponent()
	return nil
}

// Pass gives up the turn. Two consecutive passes enter the scoring phase.
func (g *Game) Pass(color Color) error {
	if err := g.checkTurn(color); err != nil {
		return err
	}
	g.record(Move{Color: color, Kind: KindPass})
	g.passes++
	g.toMove = color.Opponent()
	if g.passes >= 2 {
		g.status = StatusScoring
		g.dead = make(map[int]bool)
		g.accepted = [3]bool{}
	}
	return nil
}

// Resign ends the game immediately in the opponent's favour. Either player may
// resign at any time while the game is in play or being scored.
func (g *Game) Resign(color Color) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if g.status == StatusFinished {
		return ErrNotActive
	}
	g.record(Move{Color: color, Kind: KindResign})
	// A resignation makes any in-progress count moot.
	g.dead = make(map[int]bool)
	g.accepted = [3]bool{}
	g.finish(color.Opponent(), EndResign)
	return nil
}

// Resume abandons the scoring phase and returns to play, for when players
// disagree about which stones are dead. The player whose turn it was continues.
func (g *Game) Resume(color Color) error {
	if color != Black && color != White {
		return ErrBadColor
	}
	if g.status != StatusScoring {
		return ErrNotScoring
	}
	g.record(Move{Color: color, Kind: KindResume})
	g.status = StatusActive
	g.passes = 0
	g.dead = make(map[int]bool)
	g.accepted = [3]bool{}
	return nil
}

// record appends to the log. A new move answers any open undo request.
func (g *Game) record(m Move) {
	g.moves = append(g.moves, m)
	g.undoBy = Empty
	g.undoDeclined = false
}

func (g *Game) finish(winner Color, reason EndReason) {
	g.status = StatusFinished
	g.winner = winner
	g.reason = reason
}

// IllegalReason explains why an empty point cannot be played.
type IllegalReason string

const (
	ReasonKo      IllegalReason = "ko"
	ReasonSuicide IllegalReason = "suicide"
)

// IllegalPoint is an empty intersection the player to move may not play.
type IllegalPoint struct {
	Point  Point         `json:"point"`
	Reason IllegalReason `json:"reason"`
}

// IllegalPoints lists every empty intersection the player to move cannot
// play, with the reason. Occupied points are omitted (they are obviously
// unplayable). Returns nil outside the active phase.
func (g *Game) IllegalPoints() []IllegalPoint {
	if g.status != StatusActive {
		return nil
	}
	var out []IllegalPoint
	for i, c := range g.board.cells {
		if c != Empty {
			continue
		}
		p := g.board.point(i)
		_, _, err := g.check(g.toMove, p)
		switch {
		case errors.Is(err, ErrKo):
			out = append(out, IllegalPoint{Point: p, Reason: ReasonKo})
		case errors.Is(err, ErrSuicide):
			out = append(out, IllegalPoint{Point: p, Reason: ReasonSuicide})
		}
	}
	return out
}
