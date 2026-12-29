//go:build ignore

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

// The waiting player owns the challenge. One reservation covers practice,
// the response prompt and the handoff to a fresh GGPO session.
type duel struct {
	deadline                              time.Time
	accepted, ready                       [2]bool
	cancelled, started, counted, mismatch bool
	reports                               [2]*report
	again                                 [2]bool
	noRematch                             bool
	next                                  string
}

type report struct {
	Winner int
	Digest string
}

type record struct {
	Player                      int
	Wins, Draws, Losses, Streak int
}

func (r record) points() int { return 3*r.Wins + r.Draws }

func (p *pair) holdsSeats(now time.Time) bool {
	if p == nil || p.finished || !now.Before(p.expires) {
		return false
	}
	switch p.duel.state(now) {
	case "offer", "loading", "play":
		return true
	}
	return false
}

func (d *duel) state(now time.Time) string {
	switch {
	case d.cancelled:
		return "cancelled"
	case d.mismatch:
		return "mismatch"
	case d.counted:
		return "counted"
	case d.started:
		return "play"
	case !now.Before(d.deadline):
		d.cancelled = true
		return "cancelled"
	case d.accepted[0] && d.accepted[1]:
		return "loading"
	default:
		return "offer"
	}
}

func (d *duel) respond(now time.Time, i int, action string) {
	if d.state(now) == "cancelled" || d.started {
		return
	}
	switch action {
	case "decline":
		d.cancelled = true
	case "ready", "accept":
		if !d.accepted[i] {
			d.accepted[i] = true
			if d.accepted[1-i] {
				d.deadline = now.Add(65 * time.Second)
			}
		}
		if action == "ready" {
			d.ready[i] = true
		}
		d.started = d.ready[0] && d.ready[1]
	}
}

// Scores are per invitation and recreational. Clients can only report a
// finished human round once. A disagreement awards neither player a point.
func (p *pair) submit(side int, r report) {
	d := &p.duel
	if p.finished || !d.started || d.counted || d.mismatch || d.reports[side] != nil {
		return
	}
	d.reports[side] = &r
	other := d.reports[1-side]
	if other == nil {
		return
	}
	if *other != r {
		d.mismatch = true
		return
	}
	d.counted = true
	for i, player := range p.members {
		stats := &player.stats
		switch {
		case r.Winner < 0:
			stats.Draws++
			stats.Streak = 0
		case r.Winner == i:
			stats.Wins++
			stats.Streak++
		default:
			stats.Losses++
			stats.Streak = 0
		}
	}
}

// Reserve a new lobby only after both seats agree. Retrying the request
// after a lost reply returns the same ticket, never a second pairing.
// The caller holds s.mu.
func (s *playtest) rematch(p *pair, id string, side int, action string, now time.Time) (bool, string) {
	d := &p.duel
	if !d.counted || d.noRematch || p.finished || s.assets == nil || s.cup != nil || !now.Before(p.expires) {
		return false, ""
	}
	if action == "withdraw" {
		d.noRematch = true
		if next := s.rooms[d.next]; next != nil && !next.duel.started {
			next.duel.cancelled = true
		}
		return false, ""
	}
	if d.next != "" {
		if action == "rematch" {
			if next := s.rooms[d.next]; next.holdsSeats(now) && !next.duel.started && next.members[side].reserved == d.next {
				return true, d.next
			}
		}
		return false, ""
	}
	a, b := p.members[0], p.members[1]
	if a == nil || b == nil || a == b || a.reserved != id || b.reserved != id ||
		a.removed || b.removed || a.searching || b.searching || a.game != b.game ||
		a.game != s.build+"/"+p.game || p.picks != (lineup{a.fighter, b.fighter, s.rules}) {
		return false, ""
	}
	if action == "rematch" {
		d.again[side] = true
		if d.again[1-side] {
			next := newPair(p.game, now)
			next.members = p.members
			d.next = rand.Text()
			s.rooms[d.next] = next
			a.reserved, b.reserved = d.next, d.next
			// Give both browsers time to collect the ticket.
			p.expires = now.Add(30 * time.Second)
		}
	}
	return true, d.next
}

func (s *playtest) duelState(w http.ResponseWriter, r *http.Request, v *viewer) {
	action := r.URL.Query().Get("action")
	var result report
	if action == "result" {
		result.Winner = -2
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&result)
		_, invalid := hex.DecodeString(result.Digest)
		if err != nil || invalid != nil || len(result.Digest) != 64 || result.Winner < -1 || result.Winner > 1 {
			http.Error(w, "Invalid result", http.StatusBadRequest)
			return
		}
	}
	now := time.Now()
	s.mu.Lock()
	id := r.URL.Query().Get("room")
	p := s.rooms[id]
	if p == nil || !now.Before(p.expires) || (p.members[0] != v && p.members[1] != v) {
		s.mu.Unlock()
		http.Error(w, "The challenge expired", http.StatusGone)
		return
	}
	side := 0
	if p.members[1] == v {
		side = 1
	}
	switch action {
	case "result":
		counted := p.duel.counted
		p.submit(side, result)
		if !counted && p.duel.counted && !p.duel.noRematch {
			// Give both players time to decide even after a late second report.
			p.expires = now.Add(30 * time.Second)
		}
	case "left":
		if !p.duel.counted {
			p.finished = true
		}
	case "check", "rematch", "withdraw":
	case "ready", "decline", "accept":
		if p.finished {
			break
		}
		started := p.duel.started
		p.duel.respond(now, side, action)
		if s.assets != nil && p.picks.P1 == "" && p.duel.accepted[0] && p.duel.accepted[1] {
			p.picks = lineup{p.members[0].fighter, p.members[1].fighter, s.rules}
		}
		if !started && p.duel.started {
			p.expires = now.Add(15 * time.Minute)
			if s.assets != nil && p.members[0].share && p.members[1].share {
				p.feed = newFeed()
			}
		}
	default:
		s.mu.Unlock()
		http.Error(w, "Unknown request", http.StatusBadRequest)
		return
	}
	// The first report starts a short window for a matching result. A
	// repeated report must not extend it or keep the tournament waiting.
	if p.finished || p.duel.cancelled || p.duel.reports[0] != nil || p.duel.reports[1] != nil {
		if end := now.Add(30 * time.Second); end.Before(p.expires) {
			p.expires = end
		}
	}
	s.updateCup(now)
	state := p.duel.state(now)
	if p.finished && !p.duel.counted {
		state = "cancelled"
	}
	feed := ""
	if !isActive(p, now) {
		p.feed.stop()
	} else if side == 0 && p.feed != nil {
		feed = p.feed.id
	}
	picks := p.picks
	again, next := s.rematch(p, id, side, action, now)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		State   string
		Host    bool
		Feed    string
		Lineup  lineup
		Rematch bool
		Next    string
	}{state, side == 0, feed, picks, again, next})
}

func (s *playtest) standings(w http.ResponseWriter, v *viewer) {
	s.mu.Lock()
	var rows []record
	for _, user := range s.sessions {
		r := user.stats
		if user == v || r.Wins+r.Draws+r.Losses > 0 {
			rows = append(rows, r)
		}
	}
	me := v.stats.Player
	s.mu.Unlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].points() != rows[j].points() {
			return rows[i].points() > rows[j].points()
		}
		return rows[i].Player < rows[j].Player
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Me   int
		Rows []record
	}{me, rows})
}
