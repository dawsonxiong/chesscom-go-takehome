package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"gogame/internal/game"
	"gogame/internal/sgf"
	"gogame/internal/store"
)

// Komi is fixed at 7.5 for area scoring (DECISIONS.md D3); the half point
// rules out draws.
const Komi = 7.5

// ValidSizes are the board sizes offered to players (D1).
var ValidSizes = map[int]bool{9: true, 13: true, 19: true}

// Service-level errors, mapped to HTTP statuses in http.go.
var (
	ErrBadSize      = errors.New("board size must be 9, 13 or 19")
	ErrBadColor     = errors.New(`color must be "black", "white" or "random"`)
	ErrUnauthorized = errors.New("missing or invalid seat token")
	ErrSeatTaken    = errors.New("both seats are taken")
	ErrWaiting      = errors.New("waiting for an opponent to join")
	ErrStale        = errors.New("game has moved on; refresh and try again")
	ErrNotFinished  = errors.New("the game record is available once the game is over")
)

// Service orchestrates a request: load + lock the game, replay the log through
// the rules engine, apply the action, persist, then broadcast the new state.
type Service struct {
	store *store.Store
	hub   *Hub
	log   *slog.Logger
}

func NewService(st *store.Store, hub *Hub, log *slog.Logger) *Service {
	return &Service{store: st, hub: hub, log: log}
}

// Seat is returned to a player who creates or joins a game. The token is
// shown exactly once; only its hash is stored.
type Seat struct {
	Color string `json:"color"`
	Token string `json:"token"`
	State State  `json:"state"`
}

// Create starts a game with the creator seated as the colour they chose
// ("black", "white" or "random"; empty means black). The server makes the
// random draw, so a client cannot bias it.
func (s *Service) Create(ctx context.Context, size int, choice, name string) (*Seat, error) {
	if !ValidSizes[size] {
		return nil, ErrBadSize
	}
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	color, err := chooseColor(choice, coinFlip)
	if err != nil {
		return nil, err
	}
	token, hash, err := newToken()
	if err != nil {
		return nil, err
	}
	// Ids are random; retry on the (astronomically unlikely) collision.
	for attempt := 0; ; attempt++ {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		err = s.store.CreateGame(ctx, id, size, Komi, color, hash, name)
		if errors.Is(err, store.ErrDuplicateID) && attempt < 3 {
			continue
		}
		if err != nil {
			return nil, err
		}
		st, err := s.State(ctx, id)
		if err != nil {
			return nil, err
		}
		return &Seat{Color: color.String(), Token: token, State: *st}, nil
	}
}

// chooseColor resolves the creator's choice; flip supplies the random draw.
func chooseColor(choice string, flip func() (bool, error)) (game.Color, error) {
	switch choice {
	case "", "black":
		return game.Black, nil
	case "white":
		return game.White, nil
	case "random":
		heads, err := flip()
		if err != nil {
			return game.Empty, err
		}
		if heads {
			return game.White, nil
		}
		return game.Black, nil
	}
	return game.Empty, ErrBadColor
}

func coinFlip() (bool, error) {
	b := make([]byte, 1)
	if _, err := rand.Read(b); err != nil {
		return false, fmt.Errorf("random colour: %w", err)
	}
	return b[0]&1 == 1, nil
}

// Join seats the caller, optionally named, in whichever seat the creator left open.
func (s *Service) Join(ctx context.Context, id, name string) (*Seat, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	token, hash, err := newToken()
	if err != nil {
		return nil, err
	}
	var color game.Color
	st, err := s.mutate(ctx, id, func(rec *store.Record, g *game.Game) (*store.Change, error) {
		// rec is updated too, so buildState sees the seat filled.
		switch {
		case rec.BlackTokenHash == nil:
			color, rec.BlackTokenHash, rec.BlackName = game.Black, hash, name
			return &store.Change{BlackTokenHash: hash, BlackName: name, Derived: derived(g, true)}, nil
		case rec.WhiteTokenHash == nil:
			color, rec.WhiteTokenHash, rec.WhiteName = game.White, hash, name
			return &store.Change{WhiteTokenHash: hash, WhiteName: name, Derived: derived(g, true)}, nil
		}
		return nil, ErrSeatTaken
	})
	if err != nil {
		return nil, err
	}
	return &Seat{Color: color.String(), Token: token, State: *st}, nil
}

// State loads and replays a game for reading.
func (s *Service) State(ctx context.Context, id string) (*State, error) {
	rec, err := s.store.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	g, err := replay(rec)
	if err != nil {
		return nil, err
	}
	st := buildState(rec, g)
	return &st, nil
}

// MoveRequest is a play, pass or resign. MoveNumber must equal the state's
// current moveNumber (optimistic check against stale clients and
// double-submits); it is ignored for resignations, which are always allowed.
type MoveRequest struct {
	Kind       game.MoveKind `json:"kind"`
	X          int           `json:"x"`
	Y          int           `json:"y"`
	MoveNumber int           `json:"moveNumber"`
}

func (s *Service) Move(ctx context.Context, id, token string, req MoveRequest) (*State, error) {
	return s.seated(ctx, id, token, func(rec *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if req.Kind != game.KindResign && req.MoveNumber != g.MoveCount() {
			return nil, ErrStale
		}
		var err error
		switch req.Kind {
		case game.KindPlay:
			err = g.Play(me, game.Point{X: req.X, Y: req.Y})
		case game.KindPass:
			err = g.Pass(me)
		case game.KindResign:
			err = g.Resign(me)
		default:
			return nil, fmt.Errorf("%w: unknown move kind %q", errBadRequest, req.Kind)
		}
		if err != nil {
			return nil, err
		}
		last, _ := g.LastMove()
		return &store.Change{NewMoves: []game.Move{last}, Derived: derived(g, true)}, nil
	})
}

func (s *Service) ToggleDead(ctx context.Context, id, token string, p game.Point) (*State, error) {
	return s.seated(ctx, id, token, func(_ *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if err := g.ToggleDead(me, p); err != nil {
			return nil, err
		}
		return &store.Change{Derived: derived(g, true)}, nil
	})
}

func (s *Service) Accept(ctx context.Context, id, token string) (*State, error) {
	return s.seated(ctx, id, token, func(_ *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if err := g.Accept(me); err != nil {
			return nil, err
		}
		return &store.Change{Derived: derived(g, true)}, nil
	})
}

func (s *Service) Resume(ctx context.Context, id, token string) (*State, error) {
	return s.seated(ctx, id, token, func(_ *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if err := g.Resume(me); err != nil {
			return nil, err
		}
		last, _ := g.LastMove()
		return &store.Change{NewMoves: []game.Move{last}, Derived: derived(g, true)}, nil
	})
}

// RequestUndo asks the opponent to take back the caller's latest move.
func (s *Service) RequestUndo(ctx context.Context, id, token string) (*State, error) {
	return s.seated(ctx, id, token, func(_ *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if err := g.RequestUndo(me); err != nil {
			return nil, err
		}
		return &store.Change{Derived: derived(g, true)}, nil
	})
}

// AnswerUndo accepts or declines the opponent's undo request. An accepted
// undo is appended to the log, so replay reproduces it.
func (s *Service) AnswerUndo(ctx context.Context, id, token string, accept bool) (*State, error) {
	return s.seated(ctx, id, token, func(_ *store.Record, g *game.Game, me game.Color) (*store.Change, error) {
		if !accept {
			if err := g.DeclineUndo(me); err != nil {
				return nil, err
			}
			return &store.Change{Derived: derived(g, true)}, nil
		}
		logged, err := g.AcceptUndo(me)
		if err != nil {
			return nil, err
		}
		return &store.Change{NewMoves: []game.Move{logged}, Derived: derived(g, true)}, nil
	})
}

// SGF exports a finished game. Public, like the state itself.
func (s *Service) SGF(ctx context.Context, id string) (string, error) {
	rec, err := s.store.Load(ctx, id)
	if err != nil {
		return "", err
	}
	g, err := replay(rec)
	if err != nil {
		return "", err
	}
	if g.Status() != game.StatusFinished {
		return "", ErrNotFinished
	}
	return sgf.Encode(sgf.Game{
		Size: g.Size(), Komi: g.Komi(), Date: rec.CreatedAt, Result: g.Result(), Moves: g.Moves(),
		Black: rec.BlackName, White: rec.WhiteName,
	}), nil
}

// seated wraps mutate with seat authentication and the waiting-room check.
func (s *Service) seated(ctx context.Context, id, token string,
	fn func(*store.Record, *game.Game, game.Color) (*store.Change, error),
) (*State, error) {
	return s.mutate(ctx, id, func(rec *store.Record, g *game.Game) (*store.Change, error) {
		me := seatFor(rec, token)
		if me == game.Empty {
			return nil, ErrUnauthorized
		}
		if !rec.BothSeated() {
			return nil, ErrWaiting
		}
		return fn(rec, g, me)
	})
}

// mutate is the single write path: lock, replay, apply, persist, publish.
func (s *Service) mutate(ctx context.Context, id string,
	fn func(*store.Record, *game.Game) (*store.Change, error),
) (*State, error) {
	var out State
	err := s.store.Update(ctx, id, func(rec *store.Record) (*store.Change, error) {
		g, err := replay(rec)
		if err != nil {
			return nil, err
		}
		ch, err := fn(rec, g)
		if err != nil {
			return nil, err
		}
		out = buildState(rec, g)
		out.Version += len(ch.NewMoves) // rec.Moves does not include them yet
		return ch, nil
	})
	if err != nil {
		return nil, err
	}
	// Publish only after commit so subscribers never see uncommitted state.
	if payload, err := json.Marshal(out); err == nil {
		s.hub.Publish(id, payload)
	} else {
		s.log.Error("encode state for broadcast", "game", id, "err", err)
	}
	return &out, nil
}

func replay(rec *store.Record) (*game.Game, error) {
	g, err := game.Replay(rec.Size, rec.Komi, rec.Moves)
	if err != nil {
		return nil, fmt.Errorf("replay game %s: %w", rec.ID, err)
	}
	if err := g.RestoreScoring(rec.Dead, rec.BlackAccepted, rec.WhiteAccepted); err != nil {
		return nil, fmt.Errorf("restore scoring for %s: %w", rec.ID, err)
	}
	if err := g.RestoreUndo(parseColor(rec.UndoBy), rec.UndoDeclined); err != nil {
		return nil, fmt.Errorf("restore undo for %s: %w", rec.ID, err)
	}
	return g, nil
}

func parseColor(s string) game.Color {
	switch s {
	case "black":
		return game.Black
	case "white":
		return game.White
	}
	return game.Empty
}

func seatFor(rec *store.Record, token string) game.Color {
	if token == "" {
		return game.Empty
	}
	h := hashToken(token)
	if rec.BlackTokenHash != nil && subtle.ConstantTimeCompare(h, rec.BlackTokenHash) == 1 {
		return game.Black
	}
	if rec.WhiteTokenHash != nil && subtle.ConstantTimeCompare(h, rec.WhiteTokenHash) == 1 {
		return game.White
	}
	return game.Empty
}

func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// newID returns a short, URL-friendly id without look-alike characters.
func newID() (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	// Rejection sampling: only accept bytes below the largest multiple of
	// len(alphabet) so every character is equally likely.
	const limit = 256 - 256%len(alphabet)
	out := make([]byte, 0, 10)
	buf := make([]byte, 16)
	for len(out) < cap(out) {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("generate id: %w", err)
		}
		for _, v := range buf {
			if int(v) < limit && len(out) < cap(out) {
				out = append(out, alphabet[int(v)%len(alphabet)])
			}
		}
	}
	return string(out), nil
}
