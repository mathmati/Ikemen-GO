//go:build ignore

package main

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"
)

// One scheduled game at a time so everyone else can watch. All transitions
// run under playtest.mu, including the second player's result submission.
type fixture struct {
	P1, P2, Round int
	Stage         string
}

type outcome struct {
	fixture
	Winner   int // zero for a draw
	Walkover bool
}

type tournament struct {
	Mode, Phase, Notice string
	Turn, Champion      int
	Entries             []int
	Games               []fixture
	Results             []outcome
	Points              map[int]int
	Ready               map[int]bool

	participants map[int]*viewer
	survivors    []int
	game, live   string
}

// Rotate around a fixed position. Zero represents a bye.
func roundRobin(ids []int) []fixture {
	ring := slices.Clone(ids)
	if len(ring)%2 != 0 {
		// Fix the bye in place so each real player spends equal time on
		// both sides as the other positions rotate.
		ring = append([]int{0}, ring...)
	}
	var games []fixture
	for r := 1; r < len(ring); r++ {
		for i := 0; i < len(ring)/2; i++ {
			a, b := ring[i], ring[len(ring)-1-i]
			if a == 0 || b == 0 {
				continue
			}
			if (i == 0 && r%2 == 0) || (i > 0 && i%2 == 1) {
				a, b = b, a
			}
			games = append(games, fixture{a, b, r, "League"})
		}
		last := ring[len(ring)-1]
		copy(ring[2:], ring[1:])
		ring[1] = last
	}
	return games
}

func (t *tournament) knockout(ids []int, round int, stage string) {
	if len(ids) == 1 {
		t.Champion = ids[0]
		t.Phase = "done"
		return
	}
	// First seeds get byes in the opening round only.
	size := 1
	for size*2 < len(ids) {
		size *= 2
	}
	byes := 2*size - len(ids)
	t.survivors = slices.Clone(ids[:byes])
	for i := byes; i < size; i++ {
		t.Games = append(t.Games, fixture{ids[i], ids[len(ids)-1-i+byes], round, stage})
	}
}

func (t *tournament) advance(winner int, walkover bool) {
	g := t.Games[0]
	t.Results = append(t.Results, outcome{g, winner, walkover})
	if g.Stage != "League" && winner == 0 {
		t.Notice = "Draw. Ready up again for the decider."
		return
	}
	t.Games = t.Games[1:]
	if g.Stage != "League" {
		t.survivors = append(t.survivors, winner)
		if len(t.Games) == 0 {
			t.knockout(t.survivors, g.Round+1, g.Stage)
		}
		return
	}
	if winner == 0 {
		t.Points[g.P1]++
		t.Points[g.P2]++
	} else {
		t.Points[winner] += 3
	}
	if len(t.Games) > 0 {
		return
	}
	var leaders []int
	for _, id := range t.Entries {
		if len(leaders) == 0 || t.Points[id] > t.Points[leaders[0]] {
			leaders = []int{id}
		} else if t.Points[id] == t.Points[leaders[0]] {
			leaders = append(leaders, id)
		}
	}
	t.knockout(leaders, 1, "Tiebreak")
}

func (s *playtest) nextTurn(note string) {
	s.turn++
	t := s.cup
	t.Turn, t.Phase, t.Notice, t.live = s.turn, "ready", note, ""
	t.Ready = make(map[int]bool)
}

func (s *playtest) updateCup(now time.Time) {
	t := s.cup
	if t == nil || t.live == "" {
		return
	}
	p := s.rooms[t.live]
	if p != nil && p.duel.counted {
		winner := 0
		if side := p.duel.reports[0].Winner; side >= 0 {
			winner = p.members[side].stats.Player
		}
		s.nextTurn("")
		t.advance(winner, false)
		return
	}
	if p != nil && now.Before(p.expires) && !p.finished {
		switch p.duel.state(now) {
		case "offer", "loading", "play":
			return
		}
	}
	if p != nil {
		p.feed.stop()
		p.finished = true
	}
	s.nextTurn("Game interrupted or results did not agree. The organiser can retry or award a walkover.")
	t.Phase = "hold"
}

func (s *playtest) busy(v *viewer, now time.Time) bool {
	p := s.rooms[v.reserved]
	return v.searching || isActive(p, now) || (p != nil && !p.finished && !p.duel.started && p.duel.state(now) != "cancelled")
}

func (s *playtest) tournamentAction(v *viewer, a action, now time.Time) error {
	t := s.cup
	id := v.stats.Player
	if s.owner != v && a.Action != "register" && a.Action != "drop" && a.Action != "ready" {
		return errors.New("Only the organiser can run the tournament")
	}
	if a.Action == "create" && t == nil && (a.Mode == "league" || a.Mode == "knockout") {
		for _, p := range s.sessions {
			if s.busy(p, now) {
				return errors.New("Finish current matches and searches first")
			}
		}
		s.turn++
		s.cup = &tournament{Mode: a.Mode, Phase: "signup", Turn: s.turn, participants: make(map[int]*viewer), Points: make(map[int]int)}
		return nil
	}
	if t == nil || t.Turn != a.Turn {
		return errors.New("The tournament has changed. Check the schedule")
	}
	if a.Action == "close" && t.live == "" {
		s.cup = nil
		return nil
	}
	if t.Phase == "signup" {
		switch a.Action {
		case "register":
			if t.participants[id] != nil || len(t.Entries) >= 8 || s.busy(v, now) || v.game == "" {
				return errors.New("Choose your fighter or check for a free seat")
			}
			t.Entries = append(t.Entries, id)
			t.participants[id] = v
			return nil
		case "drop", "remove":
			if a.Action == "remove" {
				id = a.Target
			}
			if i := slices.Index(t.Entries, id); i >= 0 {
				delete(t.participants, id)
				t.Entries = slices.Delete(t.Entries, i, i+1)
				return nil
			}
		case "start":
			if len(t.Entries) < 2 {
				return errors.New("At least two players need to enter")
			}
			game := t.participants[t.Entries[0]].game
			for _, p := range t.participants {
				if now.Sub(p.seen) > 15*time.Second || game == "" || p.game != game || s.busy(p, now) {
					return errors.New("Everyone entered must be online with the same game")
				}
			}
			t.game = game
			if t.Mode == "league" {
				t.Games = roundRobin(t.Entries)
			} else {
				t.knockout(t.Entries, 1, "Knockout")
			}
			s.nextTurn("")
			return nil
		}
	}
	if len(t.Games) == 0 {
		return errors.New("No active fixture")
	}
	g := t.Games[0]
	switch a.Action {
	case "ready":
		if t.Phase != "ready" || (id != g.P1 && id != g.P2) || s.busy(v, now) || v.game != t.game {
			return errors.New("Only the scheduled players can ready up with the same game")
		}
		t.Ready[id] = !t.Ready[id]
		if t.Ready[g.P1] && t.Ready[g.P2] {
			a, b := t.participants[g.P1], t.participants[g.P2]
			if now.Sub(a.seen) > 15*time.Second || now.Sub(b.seen) > 15*time.Second || a.game != b.game || s.busy(a, now) || s.busy(b, now) {
				s.nextTurn("Both fighters need to be online and ready.")
				return nil
			}
			p := newPair(strings.SplitN(t.game, "/", 2)[1], now)
			t.live = rand.Text()
			t.Phase = "playing"
			p.members = [2]*viewer{a, b}
			s.rooms[t.live] = p
			a.reserved, b.reserved = t.live, t.live
		}
		return nil
	case "retry":
		if t.Phase == "hold" {
			s.nextTurn("")
			return nil
		}
	case "award":
		if (t.Phase == "ready" || t.Phase == "hold") && (a.Target == g.P1 || a.Target == g.P2) {
			s.nextTurn("")
			t.advance(a.Target, true)
			return nil
		}
	case "interrupt":
		if t.live != "" {
			if p := s.rooms[t.live]; p != nil {
				p.feed.stop()
				p.finished = true
			}
			s.updateCup(now)
			return nil
		}
	}
	return errors.New("That action is no longer available")
}
