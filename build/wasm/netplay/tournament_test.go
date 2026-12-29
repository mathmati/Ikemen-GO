//go:build ignore

package main

import (
	"testing"
	"time"
)

func cupSetup(t *testing.T, n int, mode string) (*playtest, []*viewer, func(int, string, int)) {
	t.Helper()
	s, p := testRoom(n + 1)
	act := func(id int, cmd string, target int) {
		t.Helper()
		err := s.change(p[id-1], action{Action: cmd, Turn: s.turn, Mode: mode, Target: target}, time.Now())
		if err != nil {
			t.Fatalf("%s %d: %v", cmd, id, err)
		}
	}
	act(1, "create", 0)
	for i := 1; i <= n; i++ {
		act(i, "register", 0)
	}
	act(1, "start", 0)
	return s, p, act
}

func TestTournamentSchedule(t *testing.T) {
	for n := 2; n <= 8; n++ {
		for _, mode := range []string{"league", "knockout"} {
			s, _, act := cupSetup(t, n, mode)
			c := s.cup
			pairs := map[[2]int]bool{}
			rounds := map[[2]int]bool{}
			for steps := 0; c.Phase != "done"; steps++ {
				if steps > 40 {
					t.Fatal("schedule not finished")
				}
				g := c.Games[0]
				if g.P1 == g.P2 || g.P1 == 0 || g.P2 == 0 {
					t.Fatal(g)
				}
				for _, id := range []int{g.P1, g.P2} {
					k := [2]int{g.Round, id}
					if rounds[k] {
						t.Fatal("twice in round", g)
					}
					rounds[k] = true
				}
				x := [2]int{min(g.P1, g.P2), max(g.P1, g.P2)}
				if pairs[x] {
					t.Fatal("duplicate game", g)
				}
				pairs[x] = true
				act(g.P1, "ready", 0)
				act(g.P2, "ready", 0)
				game := s.rooms[c.live]
				if game.members[0].stats.Player != g.P1 || game.members[1].stats.Player != g.P2 {
					t.Fatal("wrong game")
				}
				game.duel.started = true
				side := 0
				if g.P1 > g.P2 {
					side = 1
				}
				r := report{side, "result"}
				game.submit(0, r)
				s.updateCup(time.Now())
				if c.Phase != "playing" {
					t.Fatal("single report advanced")
				}
				game.submit(1, r)
				s.updateCup(time.Now())
				s.updateCup(time.Now())
			}
			want := n - 1
			if mode == "league" {
				want = n * (n - 1) / 2
			}
			if c.Champion != 1 || len(pairs) != want || len(c.Results) != want {
				t.Fatal(n, mode, c.Champion, len(pairs))
			}
		}
	}
}

func TestTournamentRecovery(t *testing.T) {
	s, p, act := cupSetup(t, 3, "league")
	c := s.cup
	deny := func(id int, cmd string, turn int) {
		t.Helper()
		if s.change(p[id-1], action{Action: cmd, Turn: turn, Target: 2}, time.Now()) == nil {
			t.Fatal(cmd)
		}
	}
	deny(4, "ready", c.Turn)
	deny(2, "close", c.Turn)
	deny(4, "award", c.Turn)
	deny(1, "remove", c.Turn)
	deny(1, "award", c.Turn-1)
	g := c.Games[0]
	act(g.P1, "ready", 0)
	act(g.P2, "ready", 0)
	deny(1, "award", c.Turn)
	deny(1, "close", c.Turn)
	old := s.rooms[c.live]
	old.duel.started = true
	old.submit(0, report{0, "one"})
	old.submit(1, report{0, "two"})
	s.updateCup(time.Now())
	if c.Phase != "hold" || len(c.Results) != 0 || !old.finished {
		t.Fatal("mismatch")
	}
	act(1, "retry", 0)
	act(g.P1, "ready", 0)
	act(g.P2, "ready", 0)
	s.updateCup(time.Now().Add(3 * time.Minute))
	if c.Phase != "hold" {
		t.Fatal("timeout")
	}
	for range 3 {
		s.nextTurn("")
		c.advance(0, false)
	}
	if c.Games[0].Stage != "Tiebreak" || c.Points[1] != 2 {
		t.Fatal(c.Games, c.Points)
	}
	g = c.Games[0]
	c.advance(0, false)
	if g != c.Games[0] {
		t.Fatal("draw")
	}
	for c.Phase != "done" {
		act(1, "award", c.Games[0].P1)
	}
	if c.Champion == 0 || !c.Results[len(c.Results)-1].Walkover {
		t.Fatal("no champion")
	}
	act(1, "close", 0)
	if s.cup != nil {
		t.Fatal("close")
	}
}

func TestEntryRules(t *testing.T) {
	s, p := testRoom(9)
	change := func(i int, cmd string) error {
		return s.change(p[i], action{Action: cmd, Mode: "knockout", Turn: s.turn}, time.Now())
	}
	if change(1, "create") == nil || change(0, "create") != nil || change(0, "start") == nil {
		t.Fatal("create")
	}
	for i := range 8 {
		if change(i, "register") != nil {
			t.Fatal(i)
		}
	}
	if change(8, "register") == nil || change(1, "drop") != nil || change(8, "register") != nil {
		t.Fatal("seats")
	}
	p[2].game = "different"
	if change(0, "start") == nil {
		t.Fatal("mismatch")
	}
}

func TestLeagueSides(t *testing.T) {
	for n := 2; n <= 8; n++ {
		entries := []int{8, 3, 5, 1, 2, 10, 4, 7}[:n]
		balance := map[int]int{}
		for _, g := range roundRobin(entries) {
			balance[g.P1]++
			balance[g.P2]--
		}
		for _, id := range entries {
			if d := balance[id]; d < -1 || d > 1 {
				t.Errorf("%d entries, player %d has %d extra games on one side", n, id, d)
			}
		}
	}
}
