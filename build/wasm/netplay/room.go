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
	Muted                      bool
	ID                         int
	Name, Fighter              string
	Online, Organizer, Playing bool
}

type roomView struct {
	Messages   []message
	Live       []broadcast
	Share      bool
	Tournament *tournament
	Ticket     string
	Me         int
	Host       bool
	Rules      rules
	Players    []member
}

type action struct {
	Text                        string
	Mode                        string
	Turn, Target                int
	Share                       bool
	Action, Name, Fighter, Game string
	Rules                       rules
}

func (s *playtest) defaults() rules {
	return rules{Stage: s.assets.Stages[0].ID, Seconds: 45, Wins: 1}
}

func label(id int) string { return fmt.Sprintf("Fighter %d", id) }

func (s *playtest) available(v *viewer, name string) bool {
	for _, other := range s.sessions {
		if other != v && strings.EqualFold(name, other.name) {
			return false
		}
	}
	return true
}

func (s *playtest) initialize(v *viewer) {
	if v.name == "" {
		for id := v.stats.Player; ; id++ {
			name := label(id)
			if s.available(v, name) {
				v.name = name
				break
			}
		}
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
	return member{Muted: v.muted, ID: v.stats.Player, Name: v.name, Fighter: v.fighter,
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
		if s.busy(v, now) || (s.cup != nil && s.cup.Ready[v.stats.Player]) {
			return errors.New("Finish your match first")
		}
		name := strings.TrimSpace(a.Name)
		if !safeText(name, 20) || !hasAsset(s.assets.Fighters, a.Fighter) {
			return errors.New("Choose a valid fighter and a name up to 20 characters")
		}
		if !s.available(v, name) {
			return errors.New("That name is in use")
		}
		v.share = a.Share
		v.name, v.fighter, v.game = name, a.Fighter, a.Game
	case "rules":
		if s.owner != v {
			return errors.New("Only the organiser can change the rules")
		}
		if s.cup != nil && s.cup.Phase != "signup" {
			return errors.New("Rules are locked for this tournament")
		}
		r := a.Rules
		if (r.Seconds != 15 && r.Seconds != 30 && r.Seconds != 45 && r.Seconds != 60 && r.Seconds != 99) || r.Wins < 1 || r.Wins > 3 || !hasAsset(s.assets.Stages, r.Stage) {
			return errors.New("Invalid stage or rules")
		}
		for _, other := range s.sessions {
			if s.busy(other, now) {
				return errors.New("Wait for active matches and searches to finish")
			}
		}
		s.rules = r
	case "say", "mute", "unmute", "clear", "removeSession":
		return s.chatAction(v, a, now)
	case "create", "register", "drop", "remove", "start", "ready", "award", "retry", "interrupt", "close":
		return s.tournamentAction(v, a, now)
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
	if v.removed {
		s.mu.Unlock()
		http.Error(w, "Session removed", 410)
		return
	}
	s.initialize(v)
	v.seen = now
	s.updateCup(now)
	for id, p := range s.rooms {
		if !now.Before(p.expires) {
			p.feed.stop()
			delete(s.rooms, id)
		}
	}
	if err := s.change(v, a, now); err != nil {
		s.mu.Unlock()
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	out := roomView{Me: v.stats.Player, Host: v == s.owner, Rules: s.rules}
	out.Messages = s.messages
	out.Share = v.share
	out.Live = s.broadcasts(v, now)
	out.Tournament = s.cup
	if t := s.cup; t != nil && t.live != "" && t.live == v.reserved {
		if p := s.rooms[t.live]; p != nil && !p.duel.started {
			out.Ticket = t.live
		}
	}
	for _, person := range s.sessions {
		if !person.seen.IsZero() && !person.removed {
			out.Players = append(out.Players, s.describe(person, now))
		}
	}
	sort.Slice(out.Players, func(i, j int) bool { return out.Players[i].ID < out.Players[j].ID })
	data, _ := json.Marshal(out)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}
