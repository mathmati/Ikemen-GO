//go:build ignore

package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPracticeTransfer(t *testing.T) {
	now := time.Now()
	d := duel{deadline: now.Add(18 * time.Second)}
	d.respond(now, 1, "ready")
	if d.state(now) != "offer" {
		t.Fatal("guest started without the host")
	}
	d.respond(now, 0, "accept")
	if d.state(now.Add(20*time.Second)) != "loading" {
		t.Fatal("no time to load a fresh engine")
	}
	d.respond(now.Add(22*time.Second), 0, "ready")
	if d.state(now) != "play" {
		t.Fatal("both are ready")
	}
	d.respond(now, 1, "decline")
	if d.state(now) != "play" {
		t.Fatal("late decline affected the running match")
	}
}

func TestChallengeEnds(t *testing.T) {
	now := time.Now()
	for _, action := range []string{"decline", "expire"} {
		d := duel{deadline: now.Add(18 * time.Second)}
		d.respond(now, 1, "ready")
		if action == "decline" {
			d.respond(now, 0, action)
		}
		d.respond(now.Add(time.Minute), 0, "ready")
		if d.state(now) != "cancelled" {
			t.Fatalf("stale match after %s", action)
		}
	}
}

func TestMatchedScoresOnly(t *testing.T) {
	users := [2]*viewer{{}, {}}
	p := pair{members: users}
	ok := report{0, strings.Repeat("a", 64)}
	p.submit(0, ok)
	if p.duel.reports[0] != nil {
		t.Fatal("unstarted game")
	}
	p.duel.started = true
	p.submit(0, ok)
	p.submit(0, ok)
	if users[0].stats.Wins != 0 {
		t.Fatal("one-sided score")
	}
	p.submit(1, report{0, strings.Repeat("b", 64)})
	if !p.duel.mismatch || p.duel.counted || users[0].stats.Wins != 0 {
		t.Fatal("mismatch accepted")
	}
	p.duel = duel{started: true}
	for i := 0; i < 3; i++ {
		p.submit(1, ok)
		p.submit(0, ok)
	}
	if users[0].stats.points() != 3 || users[0].stats.Streak != 1 || users[1].stats.Losses != 1 {
		t.Fatal("duplicated points")
	}
	p.duel = duel{started: true}
	draw := report{-1, ok.Digest}
	p.submit(1, draw)
	p.submit(0, draw)
	if users[0].stats.points() != 4 || users[1].stats.points() != 1 || users[0].stats.Streak != 0 {
		t.Fatal("draw points or streak")
	}
}

func TestQuickRematch(t *testing.T) {
	s, v := testRoom(3)
	now := time.Now()
	p := newPair(strings.Repeat("a", 64), now)
	p.members = [2]*viewer{v[0], v[1]}
	p.picks = lineup{v[0].fighter, v[1].fighter, s.rules}
	s.rooms["first"] = p
	v[0].reserved, v[1].reserved = "first", "first"
	p.duel.started = true
	request := func(side int, action string) string {
		t.Helper()
		w := httptest.NewRecorder()
		s.duelState(w, httptest.NewRequest("POST", "/duel?room=first&action="+action, nil), v[side])
		if side == 2 {
			if w.Code != 410 {
				t.Fatal("spectator voted")
			}
			return ""
		}
		var reply struct{ Next string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
			t.Fatal("invalid reply")
		}
		return reply.Next
	}
	r := report{0, strings.Repeat("a", 64)}
	p.submit(0, r)
	request(0, "rematch")
	p.submit(1, r)
	request(2, "rematch")
	for range 2 {
		if request(1, "rematch") != "" || len(s.rooms) != 1 || s.busy(v[0], now) {
			t.Fatal("one vote held the room")
		}
	}
	next := request(0, "rematch")
	if next == "" || request(1, "rematch") != next || request(0, "rematch") != next || len(s.rooms) != 2 {
		t.Fatal("retry split the pairing")
	}
	q := s.rooms[next]
	if q.members != p.members || q.duel.started || q.duel.counted || q.stream == p.stream || q.game != p.game || q.feed != nil {
		t.Fatal("match state carried over")
	}
	request(1, "withdraw")
	if q.holdsSeats(now) || request(0, "rematch") != "" || v[0].stats.Wins != 1 || v[1].stats.Losses != 1 {
		t.Fatal("late cancellation changed the score or held a seat")
	}
}

func TestRematchGuards(t *testing.T) {
	for _, reason := range []string{"tournament", "expired", "rules", "changed opponent", "removed", "other build", "withdrawn", "changed fighter", "searching", "mismatch", "already playing"} {
		t.Run(reason, func(t *testing.T) {
			s, v := testRoom(2)
			now := time.Now()
			p := newPair(strings.Repeat("a", 64), now)
			p.members = [2]*viewer{v[0], v[1]}
			p.picks = lineup{v[0].fighter, v[1].fighter, s.rules}
			s.rooms["old"] = p
			v[0].reserved, v[1].reserved = "old", "old"
			p.duel.started, p.duel.counted = true, true
			vote := func(i int) string { _, next := s.rematch(p, "old", i, "rematch", now); return next }
			vote(0)
			switch reason {
			case "tournament":
				p.duel.noRematch = true
			case "expired":
				now = p.expires
			case "rules":
				s.rules.Wins++
			case "changed opponent":
				v[0].reserved = "elsewhere"
			case "removed":
				v[0].removed = true
			case "other build":
				v[0].game = "another"
			case "withdrawn":
				s.rematch(p, "old", 0, "withdraw", now)
			case "changed fighter":
				v[0].fighter = "different"
			case "searching":
				v[0].searching = true
			case "mismatch":
				p.duel.counted = false
				p.duel.mismatch = true
			case "already playing":
				next := vote(1)
				q := s.rooms[next]
				q.duel.started = true
				s.rematch(p, "old", 0, "withdraw", now)
				if !q.holdsSeats(now) {
					t.Fatal("stale cancellation stopped the fight")
				}
			}
			if vote(1) != "" {
				t.Fatal("unexpected rematch")
			}
		})
	}
}
