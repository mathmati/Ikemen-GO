//go:build ignore

package main

import (
	"errors"
	"strings"
	"time"
)

// The room keeps only recent messages in memory. No match reports,
// signalling messages or invitations are included in the transcript.
type message struct {
	Seq, Player int
	Name, Text  string
}

func (s *playtest) chatAction(v *viewer, a action, now time.Time) error {
	switch a.Action {
	case "say":
		if v.muted {
			return errors.New("The organiser has muted you")
		}
		if now.Sub(v.lastMessage) < 900*time.Millisecond {
			return errors.New("Wait a moment before sending again")
		}
		text := strings.TrimSpace(a.Text)
		if !safeText(text, 160) || strings.Contains(text, s.admin) || strings.Contains(text, s.secret) {
			return errors.New("Use up to 160 characters and keep invite links private")
		}
		s.nextMessage++
		s.messages = append(s.messages, message{s.nextMessage, v.stats.Player, v.name, text})
		if len(s.messages) > 40 {
			s.messages = s.messages[1:]
		}
		v.lastMessage = now
		return nil
	case "clear":
		if s.owner == v {
			s.messages = nil
			return nil
		}
	case "mute", "unmute":
		if s.owner == v {
			for _, p := range s.sessions {
				if p.stats.Player == a.Target && p != v {
					p.muted = a.Action == "mute"
					return nil
				}
			}
		}
	}
	return errors.New("Only the organiser can moderate other players")
}
