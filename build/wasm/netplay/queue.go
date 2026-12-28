//go:build ignore

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// The lobby still belongs to GGPO. Only pair players on the same local build.
type matchQueue struct {
	mu      sync.Mutex
	waiting map[string]*waiter
	timeout time.Duration
}

type waiter struct {
	room    chan string
	gone    <-chan struct{}
	expires time.Time
}

type pairing struct {
	Room string `json:"room,omitempty"`
	Host bool   `json:"host,omitempty"`
	CPU  bool   `json:"cpu,omitempty"`
}

func newMatchQueue(timeout time.Duration) *matchQueue {
	return &matchQueue{waiting: make(map[string]*waiter), timeout: timeout}
}

var matchKey = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,80}/[0-9a-f]{64}$`)

func (q *matchQueue) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	key := r.URL.Query().Get("game")
	if !matchKey.MatchString(key) {
		http.Error(w, "Missing game or version", http.StatusBadRequest)
		return
	}
	result, ok := q.match(r.Context(), key)
	if !ok {
		http.Error(w, "Search stopped", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (q *matchQueue) match(ctx context.Context, key string) (pairing, bool) {
	q.mu.Lock()
	if ctx.Err() != nil {
		q.mu.Unlock()
		return pairing{}, false
	}
	if prev := q.waiting[key]; prev != nil {
		delete(q.waiting, key)
		select {
		case <-prev.gone:
		default:
			if time.Now().Before(prev.expires) {
				code := rand.Text()
				prev.room <- code
				q.mu.Unlock()
				return pairing{Room: code}, true
			}
		}
	}
	if len(q.waiting) >= 64 {
		q.mu.Unlock()
		return pairing{}, false
	}
	me := &waiter{room: make(chan string, 1), gone: ctx.Done(), expires: time.Now().Add(q.timeout)}
	q.waiting[key] = me
	q.mu.Unlock()

	timer := time.NewTimer(time.Until(me.expires))
	defer timer.Stop()
	select {
	case code := <-me.room:
		return pairing{Room: code, Host: true}, true
	case <-me.gone:
	case <-timer.C:
	}

	q.mu.Lock()
	if q.waiting[key] == me {
		delete(q.waiting, key)
	}
	q.mu.Unlock()
	if ctx.Err() != nil {
		return pairing{}, false
	}
	// Pairing may have won the lock just before the deadline.
	select {
	case code := <-me.room:
		return pairing{Room: code, Host: true}, true
	default:
		return pairing{CPU: true}, true
	}
}
