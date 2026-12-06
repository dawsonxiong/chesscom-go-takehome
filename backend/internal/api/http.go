package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"gogame/internal/game"
	"gogame/internal/store"
)

var errBadRequest = errors.New("bad request")

// Handler exposes the Service over HTTP.
type Handler struct {
	svc   *Service
	hub   *Hub
	store *store.Store
	log   *slog.Logger
	// stop is closed when the server begins shutting down so long-lived SSE
	// streams end promptly instead of holding Shutdown open.
	stop <-chan struct{}
	// heartbeat keeps idle SSE connections alive through proxies.
	heartbeat time.Duration
}

func NewHandler(svc *Service, hub *Hub, st *store.Store, log *slog.Logger, stop <-chan struct{}) *Handler {
	return &Handler{svc: svc, hub: hub, store: st, log: log, stop: stop, heartbeat: 15 * time.Second}
}

// Routes returns the HTTP mux. Go 1.22+ patterns handle methods and params.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)

	mux.HandleFunc("POST /api/games", h.create)
	mux.HandleFunc("GET /api/games/{id}", h.get)
	mux.HandleFunc("GET /api/games/{id}/events", h.events)
	mux.HandleFunc("POST /api/games/{id}/join", h.join)
	mux.HandleFunc("POST /api/games/{id}/moves", h.move)
	mux.HandleFunc("POST /api/games/{id}/dead", h.toggleDead)
	mux.HandleFunc("POST /api/games/{id}/accept", h.accept)
	mux.HandleFunc("POST /api/games/{id}/resume", h.resume)
	mux.HandleFunc("POST /api/games/{id}/undo", h.requestUndo)
	mux.HandleFunc("POST /api/games/{id}/undo/accept", h.answerUndo(true))
	mux.HandleFunc("POST /api/games/{id}/undo/decline", h.answerUndo(false))
	mux.HandleFunc("GET /api/games/{id}/sgf", h.sgf)
	return h.logRequests(mux)
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.store.Ping(ctx); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Size  int    `json:"size"`
		Color string `json:"color"` // black | white | random; empty means black
		Name  string `json:"name"`  // optional display name
	}
	if !h.decode(w, r, &body) {
		return
	}
	seat, err := h.svc.Create(r.Context(), body.Size, body.Color, body.Name)
	h.respond(w, r, http.StatusCreated, seat, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.State(r.Context(), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, st, err)
}

// join takes an optional body, {"name": "..."}; no body joins unnamed.
func (h *Handler) join(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if r.ContentLength != 0 && !h.decode(w, r, &body) {
		return
	}
	seat, err := h.svc.Join(r.Context(), r.PathValue("id"), body.Name)
	h.respond(w, r, http.StatusOK, seat, err)
}

func (h *Handler) move(w http.ResponseWriter, r *http.Request) {
	var req MoveRequest
	if !h.decode(w, r, &req) {
		return
	}
	st, err := h.svc.Move(r.Context(), r.PathValue("id"), bearer(r), req)
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) toggleDead(w http.ResponseWriter, r *http.Request) {
	var p game.Point
	if !h.decode(w, r, &p) {
		return
	}
	st, err := h.svc.ToggleDead(r.Context(), r.PathValue("id"), bearer(r), p)
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Accept(r.Context(), r.PathValue("id"), bearer(r))
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) resume(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Resume(r.Context(), r.PathValue("id"), bearer(r))
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) requestUndo(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.RequestUndo(r.Context(), r.PathValue("id"), bearer(r))
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) answerUndo(accept bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, err := h.svc.AnswerUndo(r.Context(), r.PathValue("id"), bearer(r), accept)
		h.respond(w, r, http.StatusOK, st, err)
	}
}

// sgf downloads the game record. The id is checked by the lookup, so only a
// real game id (lowercase letters and digits) reaches the header.
func (h *Handler) sgf(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	text, err := h.svc.SGF(r.Context(), id)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-go-sgf; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="go-%s.sgf"`, id))
	_, _ = io.WriteString(w, text)
}

// events streams the game state as Server-Sent Events. The stream is public
// (spectators welcome) and every event is a complete State snapshot.
func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Subscribe before reading the initial state so an update that lands in
	// between is not lost.
	updates, cancel := h.hub.Subscribe(id)
	defer cancel()

	st, err := h.svc.State(r.Context(), id)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}
	initial, err := json.Marshal(st)
	if err != nil {
		h.respond(w, r, 0, nil, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // tell nginx not to buffer
	rc := http.NewResponseController(w)

	send := func(payload []byte) bool {
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	// Ask EventSource to reconnect quickly if the stream drops.
	if _, err := fmt.Fprint(w, "retry: 2000\n\n"); err != nil {
		return
	}
	if !send(initial) {
		return
	}

	ticker := time.NewTicker(h.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.stop:
			return
		case payload := <-updates:
			if !send(payload) {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

// --- plumbing ---------------------------------------------------------------

func bearer(r *http.Request) string {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
		return auth[len(prefix):]
	}
	return ""
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<12)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		h.respond(w, r, 0, nil, fmt.Errorf("%w: %v", errBadRequest, err))
		return false
	}
	return true
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorStatus maps domain errors to HTTP. This is the one place the rules
// engine's vocabulary becomes status codes the client can act on.
func errorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, errBadRequest), errors.Is(err, ErrBadSize), errors.Is(err, ErrBadColor),
		errors.Is(err, ErrBadName):
		return http.StatusBadRequest, "bad_request"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, game.ErrNotYourTurn):
		return http.StatusForbidden, "not_your_turn"
	case errors.Is(err, ErrSeatTaken):
		return http.StatusConflict, "seat_taken"
	case errors.Is(err, ErrWaiting):
		return http.StatusConflict, "waiting_for_opponent"
	case errors.Is(err, ErrStale):
		return http.StatusConflict, "stale"
	case errors.Is(err, ErrNotFinished):
		return http.StatusConflict, "game_not_finished"
	case errors.Is(err, game.ErrNotActive):
		return http.StatusConflict, "game_not_active"
	case errors.Is(err, game.ErrNotScoring):
		return http.StatusConflict, "not_scoring"
	case errors.Is(err, game.ErrKo):
		return http.StatusUnprocessableEntity, "ko"
	case errors.Is(err, game.ErrSuicide):
		return http.StatusUnprocessableEntity, "suicide"
	case errors.Is(err, game.ErrOccupied):
		return http.StatusUnprocessableEntity, "occupied"
	case errors.Is(err, game.ErrOutOfBounds):
		return http.StatusUnprocessableEntity, "out_of_bounds"
	case errors.Is(err, game.ErrNoStone):
		return http.StatusUnprocessableEntity, "no_stone"
	case errors.Is(err, game.ErrNothingToUndo):
		return http.StatusUnprocessableEntity, "nothing_to_undo"
	case errors.Is(err, game.ErrUndoPending):
		return http.StatusConflict, "undo_pending"
	case errors.Is(err, game.ErrUndoDeclined):
		return http.StatusConflict, "undo_declined"
	case errors.Is(err, game.ErrNoUndoRequest):
		return http.StatusConflict, "no_undo_request"
	}
	return http.StatusInternalServerError, "internal"
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, okStatus int, body any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		status, code := errorStatus(err)
		msg := err.Error()
		if status == http.StatusInternalServerError {
			h.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
			msg = "internal error"
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]apiError{"error": {Code: code, Message: msg}})
		return
	}
	w.WriteHeader(okStatus)
	_ = json.NewEncoder(w).Encode(body)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach Flush on the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (h *Handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		h.log.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "dur", time.Since(start).Round(time.Microsecond))
	})
}
