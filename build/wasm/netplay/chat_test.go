//go:build ignore

package main

import (
	"strings"
	"testing"
	"time"
)

func TestRoomChat(t *testing.T) {
	s, p := testRoom(3)
	now := time.Now()
	act := func(i int, cmd, text string) error {
		return s.change(p[i], action{Action: cmd, Target: 2, Text: text}, now)
	}
	for _, text := range []string{" ", strings.Repeat("a", 161), "a\u202Eb", s.origin + "/#" + s.admin, s.secret} {
		if act(1, "say", text) == nil {
			t.Fatal("bad chat accepted")
		}
	}
	if act(1, "say", "Hi") != nil || act(1, "say", "Again") == nil || act(2, "mute", "") == nil || act(0, "mute", "") != nil {
		t.Fatal("flood or mute")
	}
	now = now.Add(time.Second)
	if act(1, "say", "Hello") == nil || act(0, "unmute", "") != nil {
		t.Fatal("muted")
	}
	for range 43 {
		now = now.Add(time.Second)
		if act(1, "say", "<b>👋</b>") != nil {
			t.Fatal("plain text")
		}
	}
	if len(s.messages) != 40 || s.messages[0].Seq != 5 || s.messages[0].Name != p[1].name {
		t.Fatal("history")
	}
	if act(2, "clear", "") == nil || act(0, "clear", "") != nil || len(s.messages) != 0 {
		t.Fatal("moderation")
	}
}
