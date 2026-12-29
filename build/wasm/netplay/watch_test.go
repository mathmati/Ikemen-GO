//go:build ignore

package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestLiveConsent(t *testing.T) {
	for i := 0; i < 4; i++ {
		s, p := testRoom(3)
		p[0].share = i&1 != 0
		p[1].share = i&2 != 0
		game := newPair("abc", time.Now())
		game.members = [2]*viewer{p[0], p[1]}
		s.rooms["key"] = game
		for j := range 2 {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/duel?action=ready&room=key", nil)
			s.duelState(w, r, p[j])
			if w.Code != 200 {
				t.Fatal(w.Body.String())
			}
		}
		if (game.feed != nil) != (i == 3) {
			t.Fatal("two consents required")
		}
		if game.feed == nil {
			continue
		}
		for _, test := range []struct {
			v     *viewer
			query string
		}{{p[2], "&publish=1"}, {p[0], ""}, {p[1], ""}, {p[1], "&publish=1"}} {
			w := httptest.NewRecorder()
			s.watch(w, httptest.NewRequest("GET", "/watch?id="+game.feed.id+test.query, nil), test.v)
			if w.Code != 404 {
				t.Fatal("wrong role", w.Code)
			}
		}
		s.duelState(httptest.NewRecorder(), httptest.NewRequest("POST", "/duel?action=left&room=key", nil), p[0])
		select {
		case <-game.feed.done:
		default:
			t.Fatal("stream was not stopped")
		}
	}
}

func TestLiveBackpressure(t *testing.T) {
	f := newFeed()
	f.viewers[1] = make(chan []byte, 1)
	f.viewers[2] = make(chan []byte, 1)
	if f.push([]byte("chat")) {
		t.Fatal("expected JPEG only")
	}
	for _, n := range []int{800, 100, 200, 300} {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, n, 100)), nil); err != nil {
			t.Fatal(err)
		}
		if f.push(b.Bytes()) != (n <= 640) {
			t.Fatal("image size", n)
		}
	}
	for _, ch := range f.viewers {
		if len(ch) != 1 {
			t.Fatal("expected latest only")
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(<-ch))
		if err != nil || cfg.Width != 300 {
			t.Fatal("stale")
		}
	}
}

func TestPicturePacing(t *testing.T) {
	var next time.Time
	start := time.Unix(1, 0)
	for i := range 90 {
		tick := start.Add(time.Duration(i) * time.Second / 30)
		if i%2 == 1 {
			tick = tick.Add(-8 * time.Millisecond)
		}
		if !acceptPicture(&next, tick) {
			t.Fatalf("dropped picture %d with normal jitter", i)
		}
		if acceptPicture(&next, tick) {
			t.Fatal("accepted two pictures together")
		}
	}
	resume := start.Add(time.Minute)
	if !acceptPicture(&next, resume) || acceptPicture(&next, resume.Add(time.Millisecond)) {
		t.Fatal("a pause accumulated burst credit")
	}
}

func TestLivePublisherReconnect(t *testing.T) {
	f := newFeed()
	defer f.stop()
	f.viewers[1] = make(chan []byte, 1)
	left := make(chan struct{}, 3)
	srv := httptest.NewServer(websocket.Handler(func(c *websocket.Conn) {
		f.publish(c)
		left <- struct{}{}
	}))
	defer srv.Close()
	connect := func() *websocket.Conn {
		t.Helper()
		c, err := websocket.Dial("ws"+srv.URL[4:], "", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		t.Cleanup(func() { c.Close() })
		return c
	}
	for range 2 {
		c := connect()
		var count int
		if err := websocket.JSON.Receive(c, &count); err != nil || count != 1 {
			t.Fatal("lost subscriber", count, err)
		}
		c.Close()
		select {
		case <-left:
		case <-time.After(3 * time.Second):
			t.Fatal("publisher did not detach")
		}
		if !f.live() {
			t.Fatal("lost feed between connections")
		}
	}
	f.stop()
	c := connect()
	var count int
	if err := websocket.JSON.Receive(c, &count); err == nil || f.live() {
		t.Fatal("a closed feed must not reopen")
	}
}
