//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func search(ctx context.Context, q *matchQueue, key string) <-chan *httptest.ResponseRecorder {
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		q.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "POST", "/find?game="+key, nil))
		out <- w
	}()
	return out
}

func ticket(t *testing.T, result <-chan *httptest.ResponseRecorder) pairing {
	t.Helper()
	select {
	case w := <-result:
		var p pairing
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &p) != nil {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
		}
		return p
	case <-time.After(2 * time.Second):
		t.Fatal("search did not finish")
		return pairing{}
	}
}

func TestPairCompatiblePlayers(t *testing.T) {
	q := newMatchQueue(300 * time.Millisecond)
	a := "rev-A/" + strings.Repeat("a", 64)
	b := "rev-B/" + strings.Repeat("a", 64)
	c := "rev-A/" + strings.Repeat("b", 64)
	keys := []string{a, b, c, a, c, b, a, a}
	rooms := make(map[string]string)
	hosts, guests := make(map[string]int), make(map[string]int)
	results := make([]<-chan *httptest.ResponseRecorder, len(keys))
	for i, key := range keys {
		results[i] = search(t.Context(), q, key)
	}
	for i, result := range results {
		r := ticket(t, result)
		if r.CPU || r.Room == "" || rooms[r.Room] != "" && rooms[r.Room] != keys[i] {
			t.Fatal("players matched across versions or file sets")
		}
		rooms[r.Room] = keys[i]
		if r.Host {
			hosts[r.Room]++
		} else {
			guests[r.Room]++
		}
	}
	if len(rooms) != 4 {
		t.Fatal("expected four separate rooms")
	}
	for room := range rooms {
		if hosts[room] != 1 || guests[room] != 1 {
			t.Fatal("each room needs one host and one guest")
		}
	}
}

func TestCancelAndFallback(t *testing.T) {
	q := newMatchQueue(80 * time.Millisecond)
	key := "rev/" + strings.Repeat("f", 64)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := search(ctx, q, key)
	for {
		q.mu.Lock()
		waiting := q.waiting[key] != nil
		q.mu.Unlock()
		if waiting {
			break
		}
		select {
		case <-first:
			t.Fatal("never saw a waiting player")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	second := search(t.Context(), q, key)
	<-first
	if r := ticket(t, second); !r.CPU || r.Host || r.Room != "" {
		t.Fatal("matched with a cancelled player")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.waiting) != 0 {
		t.Fatal("stale entry after timeout")
	}
}

func TestRejectBadSearch(t *testing.T) {
	q := newMatchQueue(time.Second)
	if w := <-search(t.Context(), q, "missing"); w.Code != http.StatusBadRequest {
		t.Fatal("accepted missing content ID")
	}
	w := httptest.NewRecorder()
	q.ServeHTTP(w, httptest.NewRequest("GET", "/find", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("search should require POST")
	}
}
