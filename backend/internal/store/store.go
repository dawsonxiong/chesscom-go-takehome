// Package store persists games in MySQL. The move log is the source of truth;
// callers replay it through the rules engine to obtain board state.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"

	"gogame/internal/game"
)

// ErrNotFound is returned when a game id does not exist.
var ErrNotFound = errors.New("game not found")

// ErrDuplicateID is returned by CreateGame when the id is already taken.
var ErrDuplicateID = errors.New("duplicate game id")

// Store is a MySQL-backed game repository.
type Store struct {
	db *sql.DB
}

// New wraps an open database handle.
func New(db *sql.DB) *Store { return &Store{db: db} }

// Ping reports whether the database is reachable (used by readiness probes).
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Record is everything persisted about one game.
type Record struct {
	ID             string
	Size           int
	Komi           float64
	BlackTokenHash []byte // nil while that seat is open
	WhiteTokenHash []byte // nil while that seat is open
	BlackName      string // "" when unnamed
	WhiteName      string
	Moves          []game.Move
	Dead           []game.Point
	BlackAccepted  bool
	WhiteAccepted  bool
	UndoBy         string // "", black, white: a player waiting on an undo request
	UndoDeclined   bool
	CreatedAt      time.Time
}

// Derived is the state computed from the engine after a change and written
// back alongside the log, so the row is queryable without replaying.
type Derived struct {
	Status        string // waiting | active | scoring | finished
	Winner        string // "", black, white
	Result        string
	EndReason     string // "", score, resign
	Dead          []game.Point
	BlackAccepted bool
	WhiteAccepted bool
	UndoBy        string // "", black, white
	UndoDeclined  bool
}

// BothSeated reports whether both players have joined.
func (r *Record) BothSeated() bool {
	return r.BlackTokenHash != nil && r.WhiteTokenHash != nil
}

// CreateGame inserts a new game with the creator's seat taken and the other
// open. name may be empty.
func (s *Store) CreateGame(ctx context.Context, id string, size int, komi float64,
	creator game.Color, tokenHash []byte, name string,
) error {
	var black, white []byte
	var blackName, whiteName string
	if creator == game.White {
		white, whiteName = tokenHash, name
	} else {
		black, blackName = tokenHash, name
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO games (id, board_size, komi, status, black_token_hash, white_token_hash,
		                   black_name, white_name, dead_stones)
		VALUES (?, ?, ?, 'waiting', ?, ?, NULLIF(?, ''), NULLIF(?, ''), '[]')`,
		id, size, komi, black, white, blackName, whiteName)
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) && myErr.Number == 1062 {
		return ErrDuplicateID
	}
	if err != nil {
		return fmt.Errorf("insert game: %w", err)
	}
	return nil
}

// Load reads a game without locking (for GETs and SSE).
func (s *Store) Load(ctx context.Context, id string) (*Record, error) {
	return load(ctx, s.db, id, false)
}

// Change is what an Update callback wants written.
type Change struct {
	// NewMoves are appended to the log, numbered after the existing moves.
	NewMoves []game.Move
	// BlackTokenHash or WhiteTokenHash, if set, claims that seat; the matching
	// name, if set, is the joiner's.
	BlackTokenHash []byte
	WhiteTokenHash []byte
	BlackName      string
	WhiteName      string
	Derived        Derived
}

// Update runs fn inside a transaction holding a row lock on the game, so all
// writers to one game are serialised regardless of how many server replicas
// exist. If fn returns an error, nothing is written.
func (s *Store) Update(ctx context.Context, id string, fn func(*Record) (*Change, error)) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	rec, err := load(ctx, tx, id, true)
	if err != nil {
		return err
	}
	ch, err := fn(rec)
	if err != nil {
		return err
	}

	for i, m := range ch.NewMoves {
		var x, y sql.NullInt16
		if m.Kind == game.KindPlay {
			x = sql.NullInt16{Int16: int16(m.Point.X), Valid: true}
			y = sql.NullInt16{Int16: int16(m.Point.Y), Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO moves (game_id, move_number, color, kind, x, y)
			VALUES (?, ?, ?, ?, ?, ?)`,
			id, len(rec.Moves)+i+1, m.Color.String(), string(m.Kind), x, y); err != nil {
			return fmt.Errorf("insert move: %w", err)
		}
	}

	dead, err := json.Marshal(nonNil(ch.Derived.Dead))
	if err != nil {
		return fmt.Errorf("encode dead stones: %w", err)
	}
	blackHash, whiteHash := rec.BlackTokenHash, rec.WhiteTokenHash
	if ch.BlackTokenHash != nil {
		blackHash = ch.BlackTokenHash
	}
	if ch.WhiteTokenHash != nil {
		whiteHash = ch.WhiteTokenHash
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE games SET status = ?, black_token_hash = ?, white_token_hash = ?,
		       black_name = COALESCE(NULLIF(?, ''), black_name),
		       white_name = COALESCE(NULLIF(?, ''), white_name), dead_stones = ?,
		       black_accepted = ?, white_accepted = ?,
		       undo_requested_by = NULLIF(?, ''), undo_declined = ?,
		       winner = NULLIF(?, ''), result = NULLIF(?, ''), end_reason = NULLIF(?, '')
		WHERE id = ?`,
		ch.Derived.Status, blackHash, whiteHash, ch.BlackName, ch.WhiteName, dead,
		ch.Derived.BlackAccepted, ch.Derived.WhiteAccepted,
		ch.Derived.UndoBy, ch.Derived.UndoDeclined,
		ch.Derived.Winner, ch.Derived.Result, ch.Derived.EndReason, id); err != nil {
		return fmt.Errorf("update game: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func load(ctx context.Context, q querier, id string, forUpdate bool) (*Record, error) {
	query := `
		SELECT id, board_size, komi, black_token_hash, white_token_hash,
		       COALESCE(black_name, ''), COALESCE(white_name, ''), dead_stones, black_accepted, white_accepted,
		       COALESCE(undo_requested_by, ''), undo_declined, created_at
		FROM games WHERE id = ?`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var (
		rec  Record
		dead []byte
	)
	err := q.QueryRowContext(ctx, query, id).Scan(
		&rec.ID, &rec.Size, &rec.Komi, &rec.BlackTokenHash, &rec.WhiteTokenHash,
		&rec.BlackName, &rec.WhiteName, &dead, &rec.BlackAccepted, &rec.WhiteAccepted,
		&rec.UndoBy, &rec.UndoDeclined, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("select game: %w", err)
	}
	if err := json.Unmarshal(dead, &rec.Dead); err != nil {
		return nil, fmt.Errorf("decode dead stones: %w", err)
	}

	rows, err := q.QueryContext(ctx, `
		SELECT color, kind, x, y FROM moves WHERE game_id = ? ORDER BY move_number`, id)
	if err != nil {
		return nil, fmt.Errorf("select moves: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			color, kind string
			x, y        sql.NullInt16
		)
		if err := rows.Scan(&color, &kind, &x, &y); err != nil {
			return nil, fmt.Errorf("scan move: %w", err)
		}
		m := game.Move{Kind: game.MoveKind(kind), Color: game.Black}
		if color == "white" {
			m.Color = game.White
		}
		if x.Valid && y.Valid {
			m.Point = game.Point{X: int(x.Int16), Y: int(y.Int16)}
		}
		rec.Moves = append(rec.Moves, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate moves: %w", err)
	}
	return &rec, nil
}

func nonNil(p []game.Point) []game.Point {
	if p == nil {
		return []game.Point{}
	}
	return p
}
