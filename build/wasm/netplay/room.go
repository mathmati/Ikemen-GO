//go:build ignore

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type rules struct {
	Stage         string
	Seconds, Wins int
}

type lineup struct {
	P1, P2 string
	rules
}

type member struct {
	ID                         int
	Name, Fighter              string
	Online, Organizer, Playing bool
}

type roomView struct {
	Me      int
	Host    bool
	Rules   rules
	Players []member
}

type action struct {
	Action, Name, Fighter, Game string
	Rules                       rules
}

func (s *playtest) defaults() rules {
	return rules{Stage: s.assets.Stages[0].ID, Seconds: 45, Wins: 1}
}

func label(id int) string { return fmt.Sprintf("Fighter %d", id) }

func (s *playtest) initialize(v *viewer) {
	if v.name == "" {
		v.name = label(v.stats.Player)
		v.fighter = s.assets.Fighters[0].ID
	}
	if s.rules.Stage == "" {
		s.rules = s.defaults()
	}
}

func isActive(p *pair, now time.Time) bool {
	return p != nil && p.duel.started && !p.duel.counted && !p.duel.mismatch && !p.finished && now.Before(p.expires)
}

func (s *playtest) describe(v *viewer, now time.Time) member {
	return member{ID: v.stats.Player, Name: v.name, Fighter: v.fighter,
		Online: now.Sub(v.seen) < 15*time.Second, Organizer: v == s.owner, Playing: isActive(s.rooms[v.reserved], now)}
}

func hasAsset(items []asset, id string) bool {
	for _, a := range items {
		if a.ID == id {
			return true
		}
	}
	return false
}

func safeText(value string, limit int) bool {
	return value != "" && utf8.RuneCountInString(value) <= limit &&
		strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

func (s *playtest) change(v *viewer, a action, now time.Time) error {
	switch a.Action {
	case "":
		return nil
	case "profile":
		if !matchKey.MatchString(a.Game) || !strings.HasPrefix(a.Game, s.build+"/") {
			return errors.New("Reload the current game")
		}
		if v.searching || isActive(s.rooms[v.reserved], now) {
			return errors.New("Finish your match first")
		}
		name := strings.TrimSpace(a.Name)
		if !safeText(name, 20) || !hasAsset(s.assets.Fighters, a.Fighter) {
			return errors.New("Choose a valid fighter and a name up to 20 characters")
		}
		for _, other := range s.sessions {
			if other != v && strings.EqualFold(name, other.name) {
				return errors.New("That name is in use")
			}
		}
		v.name, v.fighter, v.game = name, a.Fighter, a.Game
	case "rules":
		if s.owner != v {
			return errors.New("Only the organiser can change the rules")
		}
		r := a.Rules
		if (r.Seconds != 15 && r.Seconds != 30 && r.Seconds != 45 && r.Seconds != 60 && r.Seconds != 99) || r.Wins < 1 || r.Wins > 3 || !hasAsset(s.assets.Stages, r.Stage) {
			return errors.New("Invalid stage or rules")
		}
		for _, other := range s.sessions {
			if other.searching || isActive(s.rooms[other.reserved], now) {
				return errors.New("Wait for active matches and searches to finish")
			}
		}
		s.rules = r
	default:
		return errors.New("Unknown room action")
	}
	return nil
}

func (s *playtest) roomState(w http.ResponseWriter, r *http.Request, v *viewer) {
	var a action
	if r.Method == "POST" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&a); err != nil || a.Action == "" {
			http.Error(w, "Invalid action", 400)
			return
		}
	}
	s.mu.Lock()
	now := time.Now()
	s.initialize(v)
	v.seen = now
	if err := s.change(v, a, now); err != nil {
		s.mu.Unlock()
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	out := roomView{Me: v.stats.Player, Host: v == s.owner, Rules: s.rules}
	for _, person := range s.sessions {
		if !person.seen.IsZero() {
			out.Players = append(out.Players, s.describe(person, now))
		}
	}
	sort.Slice(out.Players, func(i, j int) bool { return out.Players[i].ID < out.Players[j].ID })
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
