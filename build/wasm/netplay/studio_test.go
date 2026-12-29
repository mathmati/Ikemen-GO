//go:build ignore

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestStudioIsolation(t *testing.T) {
	s, players, act := cupSetup(t, 2, "knockout")
	const host = "localhost:8765"
	handler := s.studioHandler(host)
	for _, v := range players {
		v.name = "PrivateExample"
	}
	s.messages = []message{{Text: "PrivateExample"}}
	request := func(method, path, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+path, nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	for _, path := range []string{"/room", "/enter", "/find", "/duel", "/bridge", "/catalog", "/content.zip", "/watch", "/picture"} {
		if request("GET", path, "").Code != http.StatusNotFound {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"/", "/studio.css", "/studio.js", "/status"} {
		w := request("GET", path, "")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || len(w.Result().Cookies()) > 0 {
			t.Fatal(path)
		}
		if request("POST", path, "").Code != 404 || request("GET", path, "https://example.invalid").Code != 404 {
			t.Fatal("not read-only")
		}
	}
	act(1, "ready", 0)
	act(2, "ready", 0)
	game := s.rooms[s.cup.live]
	game.duel.started = true
	view := s.studioState()
	if view.Live || view.Upcoming[0].A != 1 || view.Upcoming[0].B != 2 {
		t.Fatal("unexpected fixture")
	}
	// Only a publishing feed on the current fixture can supply video.
	game.feed = newFeed()
	if s.studioState().Live {
		t.Fatal("publisher missing")
	}
	game.feed.publisher = &websocket.Conn{}
	if !s.studioState().Live || s.studioFeed(view.Turn+1) != nil {
		t.Fatal("wrong turn")
	}
	game.feed.publisher = nil
	for _, secret := range []string{"PrivateExample", s.admin, s.secret, s.cup.live, game.feed.id, "127.0.0.1", "Players", "Messages"} {
		if strings.Contains(request("GET", "/status", "").Body.String(), secret) {
			t.Fatal("unexpected data")
		}
	}
	game.submit(0, report{0, "same"})
	s.updateCup(time.Now())
	if s.studioState().Scores[0] != 0 {
		t.Fatal("uncorroborated point")
	}
	game.submit(1, report{0, "same"})
	s.updateCup(time.Now())
	if err := json.Unmarshal(request("GET", "/status", "").Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Live || view.Scores[0] != 1 || view.Champion != 1 || len(view.Played) != 1 {
		t.Fatal(view)
	}
}

func TestStudioRejectsForeignHostAndEmbedding(t *testing.T) {
	s, _ := testRoom(2)
	handler := s.studioHandler("localhost:8001")
	for _, source := range []struct{ host, site string }{{"other.invalid:8001", "none"}, {"localhost:8001", "cross-site"}, {"localhost:8001", "same-site"}} {
		r := httptest.NewRequest("GET", "http://"+source.host+"/status", nil)
		r.Header.Set("Sec-Fetch-Site", source.site)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound {
			t.Fatal("foreign page was able to read state")
		}
	}
}
