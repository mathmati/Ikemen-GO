//go:build ignore

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testRoom(n int) (*playtest, []*viewer) {
	s := newTest("http://127.0.0.1:8000", "demo")
	s.assets = &roster{catalog: catalog{Fighters: []asset{{"a", "A"}, {"b", "B"}}, Stages: []asset{{"arena", "Arena"}}}}
	var players []*viewer
	for i := 1; i <= n; i++ {
		v := &viewer{stats: record{Player: i}, seen: time.Now(), game: "demo/" + strings.Repeat("a", 64)}
		s.initialize(v)
		s.sessions[v.name] = v
		players = append(players, v)
	}
	if n > 0 {
		s.owner = players[0]
	}
	return s, players
}

func TestInvitations(t *testing.T) {
	s, _ := testRoom(0)
	for _, key := range []string{s.admin, s.secret} {
		req := httptest.NewRequest("POST", s.origin+"/enter", strings.NewReader(key))
		req.Header.Set("Origin", s.origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 204 || w.Header().Get("X-Player-Invite") != s.secret || s.secret == s.admin {
			t.Fatal("wrong invitation")
		}
		v := s.sessions[w.Result().Cookies()[0].Value]
		if (v == s.owner) != (key == s.admin) {
			t.Fatal("wrong role")
		}
	}
}

func TestRoomSetup(t *testing.T) {
	s, p := testRoom(2)
	now := time.Now()
	a := action{Action: "rules", Rules: rules{"arena", 30, 2}}
	if s.change(p[1], a, now) == nil || s.change(p[0], a, now) != nil || s.rules.Seconds != 30 {
		t.Fatal("rules")
	}
	a = action{Action: "profile", Name: "Sky", Fighter: "other", Game: p[0].game}
	if s.change(p[0], a, now) == nil {
		t.Fatal("unknown fighter")
	}
	a.Fighter = "b"
	if s.change(p[0], a, now) != nil || s.change(p[1], a, now) == nil {
		t.Fatal("conflicting names")
	}
}

func TestUniqueGuest(t *testing.T) {
	s, p := testRoom(3)
	p[0].name, p[1].name, p[2].name = "Fighter 3", "fighter 4", ""
	s.initialize(p[2])
	if p[2].name != "Fighter 5" {
		t.Fatal("duplicate default name")
	}
}

func TestLoadBeforeReady(t *testing.T) {
	s, p := testRoom(2)
	r := newPair("game", time.Now())
	r.members = [2]*viewer{p[0], p[1]}
	s.rooms["abc"] = r
	for _, v := range p {
		v.reserved = "abc"
	}
	for _, v := range p {
		s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?room=abc&action=accept", nil), v)
	}
	if r.picks.Stage != "arena" || r.picks.P1 != "a" || r.duel.started {
		t.Fatal("missing locked lineup")
	}
	if s.change(p[0], action{Action: "profile", Name: "New", Fighter: "b", Game: p[0].game}, time.Now()) == nil {
		t.Fatal("fighter changed during load")
	}
	s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?room=abc&action=ready", nil), p[1])
	if r.duel.started {
		t.Fatal("other side still loading")
	}
	s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?room=abc&action=ready", nil), p[0])
	if !r.duel.started {
		t.Fatal("both ready")
	}
}

func TestRelayHintIsPrivateToOneMatch(t *testing.T) {
	s, players := testRoom(4)
	for i, name := range []string{"one", "two"} {
		p := newPair("game", time.Now())
		p.members = [2]*viewer{players[2*i], players[2*i+1]}
		p.duel.started = true
		p.signal = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		s.rooms[name] = p
	}
	check := func(player int, path string, code int, hint string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.room(w, httptest.NewRequest("GET", path, nil), players[player])
		if w.Code != code || w.Header().Get("X-Ikemen-Relay") != hint {
			t.Fatalf("player %d at %s got %d and hint %q", player, path, w.Code, w.Header().Get("X-Ikemen-Relay"))
		}
	}
	const offer = "/offer/get?lobby_id=one-game&player_id=1"
	check(0, offer, http.StatusOK, "")
	s.rooms["one"].stream.requiresRelay.Store(true)
	check(0, offer, http.StatusNoContent, "1")
	check(1, "/answer/get?lobby_id=one-game&player_id=1", http.StatusNoContent, "1")
	check(0, "/lobby/delete?id=one-game", http.StatusOK, "")
	check(1, offer, http.StatusNotFound, "")
	check(2, offer, http.StatusNotFound, "")
	check(2, "/offer/get?lobby_id=two-game&player_id=1", http.StatusOK, "")
}

func TestSearchAfterLoadCancellation(t *testing.T) {
	s, players := testRoom(2)
	now := time.Now()
	p := newPair("game", now)
	p.members = [2]*viewer{players[0], players[1]}
	s.rooms["first"] = p
	for i, v := range players {
		v.reserved = "first"
		p.duel.respond(now, i, "accept")
	}
	s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?room=first&action=left", nil), players[1])
	for _, v := range players {
		if s.busy(v, now) {
			t.Fatal("cancelled pair still holds a seat")
		}
		checkSearch(t, s, v)
	}
}

func checkSearch(t *testing.T, s *playtest, v *viewer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	s.queue.timeout = 2 * time.Millisecond
	w := httptest.NewRecorder()
	s.find(w, httptest.NewRequestWithContext(ctx, "POST", "/find?game="+v.game, nil), v)
	if w.Code != http.StatusOK {
		t.Fatalf("search rejected with %d", w.Code)
	}
}

func TestSearchCapacityCountsOnlyCurrentGames(t *testing.T) {
	s, players := testRoom(2)
	for i := range 32 {
		p := newPair("game", time.Now())
		p.duel.started, p.duel.counted = true, true
		s.rooms[label(i)] = p
	}
	checkSearch(t, s, players[1])
}

func TestMissingReportReleasesFixture(t *testing.T) {
	s, players, act := cupSetup(t, 2, "knockout")
	act(1, "ready", 0)
	act(2, "ready", 0)
	key := s.cup.live
	p := s.rooms[key]
	p.duel.started = true
	p.expires = time.Now().Add(15 * time.Minute)
	send := func(v *viewer) {
		body := strings.NewReader(`{"Winner":0,"Digest":"` + strings.Repeat("a", 64) + `"}`)
		s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?room="+key+"&action=result", body), v)
	}
	send(players[0])
	send(players[0])
	if s.cup.Phase != "playing" || p.duel.counted {
		t.Fatal("one client advanced the fixture")
	}
	s.updateCup(time.Now().Add(31 * time.Second))
	if s.cup.Phase != "hold" || !p.finished {
		t.Fatal("an unconfirmed game kept both seats")
	}
	send(players[1])
	if len(s.cup.Results) != 0 || players[0].stats.points() != 0 {
		t.Fatal("late report scored after cancellation")
	}
}
