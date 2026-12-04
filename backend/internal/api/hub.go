package api

import "sync"

// Hub fans out game-state updates to SSE subscribers in this process.
//
// Payloads are complete state snapshots, not diffs, so a slow subscriber only
// ever needs the latest one: each subscription has a one-slot buffer and a
// newer snapshot replaces an unread older one. Publish therefore never blocks
// the request that made the move.
//
// This is single-process (see DECISIONS.md D8). Publish/Subscribe are the seam
// for a cross-replica implementation (Redis pub/sub, or MySQL version polling).
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan []byte]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: make(map[string]map[chan []byte]struct{})}
}

// Subscribe registers for updates to gameID. Call cancel when done.
func (h *Hub) Subscribe(gameID string) (updates <-chan []byte, cancel func()) {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	if h.subs[gameID] == nil {
		h.subs[gameID] = make(map[chan []byte]struct{})
	}
	h.subs[gameID][ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs[gameID], ch)
			if len(h.subs[gameID]) == 0 {
				delete(h.subs, gameID)
			}
			h.mu.Unlock()
		})
	}
}

// Publish delivers payload to every subscriber of gameID, replacing any
// snapshot they have not consumed yet.
func (h *Hub) Publish(gameID string, payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[gameID] {
		select {
		case <-ch: // drop the stale snapshot
		default:
		}
		ch <- payload // cannot block: buffer is 1, we hold the only sender lock
	}
}

// Subscribers reports the number of live subscriptions for gameID.
func (h *Hub) Subscribers(gameID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[gameID])
}
