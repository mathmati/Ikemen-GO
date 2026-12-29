//go:build ignore

package main

import (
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
