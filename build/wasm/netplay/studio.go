//go:build ignore

package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"golang.org/x/net/websocket"
)

var studioMode = flag.Bool("studio", false, "open a read-only tournament view on this PC")

//go:embed studio.html
var studioPage []byte

//go:embed studio.css
var studioCSS []byte

//go:embed studio.js
var studioJS []byte

// Only tournament positions leave the room. Never serialise the room,
// its invitations, player profiles or chat into the capture page.
type studioFixture struct {
	Round, A, B, Winner int
	Stage               string
	Walkover            bool
}

type studioView struct {
	Phase, Mode      string
	Turn, Champion   int
	Live             bool
	Scores           []int
	Played, Upcoming []studioFixture
}

func (s *playtest) studioState() studioView {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.cup
	if t == nil {
		return studioView{Phase: "standby"}
	}
	seed := func(id int) int { return slices.Index(t.Entries, id) + 1 }
	out := studioView{Phase: t.Phase, Mode: t.Mode, Turn: t.Turn, Champion: seed(t.Champion)}
	for _, id := range t.Entries {
		out.Scores = append(out.Scores, t.Points[id])
	}
	for _, r := range t.Results {
		if t.Mode == "knockout" && r.Winner != 0 {
			out.Scores[seed(r.Winner)-1]++
		}
		out.Played = append(out.Played, studioFixture{r.Round, seed(r.P1), seed(r.P2), seed(r.Winner), r.Stage, r.Walkover})
	}
	for _, g := range t.Games {
		out.Upcoming = append(out.Upcoming, studioFixture{Round: g.Round, A: seed(g.P1), B: seed(g.P2), Stage: g.Stage})
	}
	out.Live = s.studioFeed(t.Turn) != nil
	return out
}

// Caller holds the room lock. The feed exists only after both players opt in.
func (s *playtest) studioFeed(turn int) *feed {
	if s.cup == nil || s.cup.Turn != turn || s.cup.Phase != "playing" {
		return nil
	}
	p := s.rooms[s.cup.live]
	if !isActive(p, time.Now()) || p.feed == nil || !p.feed.live() {
		return nil
	}
	return p.feed
}

// Serve a separate origin on a random loopback port. This listener does
// not serve game files, issue session cookies or accept player actions.
func (s *playtest) studioHandler(host string) http.Handler {
	origin := "http://" + host
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src blob:; connect-src 'self' ws://"+host+"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		site, from := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin")
		if r.Method != "GET" || r.Host != host || (from != "" && from != origin) ||
			(site != "" && site != "none" && site != "same-origin") || !time.Now().Before(s.until) {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Path {
		case "/":
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write(studioPage)
		case "/studio.css":
			h.Set("Content-Type", "text/css")
			w.Write(studioCSS)
		case "/studio.js":
			h.Set("Content-Type", "application/javascript")
			w.Write(studioJS)
		case "/status":
			h.Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(s.studioState())
		case "/picture":
			turn, err := strconv.Atoi(r.URL.Query().Get("turn"))
			if err != nil || from != origin {
				http.NotFound(w, r)
				return
			}
			s.mu.Lock()
			f := s.studioFeed(turn)
			s.mu.Unlock()
			if f == nil {
				http.NotFound(w, r)
				return
			}
			websocket.Handler(func(c *websocket.Conn) {
				c.SetDeadline(s.until)
				// Room player IDs start at one. Reserve one viewer slot for capture.
				f.subscribe(c, 0)
			}).ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

func (s *playtest) startStudio() (*http.Server, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	// Use localhost so the game host's 127.0.0.1 cookies stay on the game origin.
	host := fmt.Sprintf("localhost:%d", ln.Addr().(*net.TCPAddr).Port)
	srv := &http.Server{Handler: s.studioHandler(host), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go srv.Serve(ln)
	fmt.Println("Local broadcast view for OBS or a separate window. Capture this page only.")
	fmt.Println("http://" + host + "/")
	return srv, nil
}
