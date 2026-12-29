//go:build ignore

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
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

func TestLandingTimeout(t *testing.T) {
	if landingTimeout("https://demo.trycloudflare.com") != 18*time.Minute {
		t.Fatal("short timeout for a temporary address")
	}
	for _, origin := range []string{"http://127.0.0.1:1234", "https://demo.trycloudflare.com.example", ""} {
		if landingTimeout(origin) != 3*time.Minute {
			t.Fatal("unexpected change to the local probe")
		}
	}
}

type landingTransport func(*http.Request) (*http.Response, error)

func (f landingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDelayedLanding(t *testing.T) {
	// Exercise the full wait without a network connection or a real delay.
	for _, test := range []struct {
		name            string
		available, stop time.Duration
		want            bool
	}{
		{"late", 14 * time.Minute, time.Hour, true},
		{"cancel", 14 * time.Minute, 5 * time.Minute, false},
		{"timeout", 20 * time.Minute, time.Hour, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				origin := "https://demo.trycloudflare.com"
				start := time.Now()
				old := http.DefaultTransport
				defer func() { http.DefaultTransport = old }()
				http.DefaultTransport = landingTransport(func(r *http.Request) (*http.Response, error) {
					if r.URL.String() != origin+"/" || r.Method != "GET" || r.Header.Get("Cookie") != "" {
						t.Fatal("unexpected request")
					}
					if time.Since(start) < test.available {
						return nil, context.DeadlineExceeded
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("Open the full invitation link"))}, nil
				})
				ctx, cancel := context.WithTimeout(context.Background(), test.stop)
				defer cancel()
				if reachable(ctx, origin) != test.want {
					t.Fatal("unexpected readiness")
				}
				elapsed := time.Since(start)
				deadline := min(test.available, test.stop, landingTimeout(origin))
				if elapsed < deadline || elapsed > deadline+10*time.Second {
					t.Fatalf("unexpected wait %s", elapsed)
				}
			})
		})
	}
}
