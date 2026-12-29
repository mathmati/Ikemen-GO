//go:build ignore

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeparateHosts(t *testing.T) {
	a := newTest("http://127.0.0.1:30001", "game")
	b := newTest("http://127.0.0.1:30002", "game")
	if a.cookieName() == b.cookieName() || a.secret == b.secret {
		t.Fatal("shared host identity")
	}
	for _, c := range []struct {
		s      *playtest
		status int
	}{{a, http.StatusNoContent}, {b, http.StatusForbidden}} {
		req := httptest.NewRequest("POST", c.s.origin+"/enter", strings.NewReader(a.secret))
		req.Header.Set("Origin", c.s.origin)
		w := httptest.NewRecorder()
		c.s.ServeHTTP(w, req)
		if w.Code != c.status {
			t.Fatalf("enter got %d, want %d", w.Code, c.status)
		}
	}
}

func TestLandingProbe(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected landing request")
		}
		w.Write([]byte("Open the full invitation link to join."))
	}))
	defer s.Close()
	if !reachable(context.Background(), s.URL) {
		t.Fatal("did not recognize the landing page")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if reachable(ctx, s.URL) {
		t.Fatal("probe succeeded after cancellation")
	}
}
