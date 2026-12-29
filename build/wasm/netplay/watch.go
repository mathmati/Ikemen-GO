//go:build ignore

package main

import (
	"bytes"
	"crypto/rand"
	"image/jpeg"
	"net/http"
	"sort"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

type broadcast struct {
	ID     string
	P1, P2 int
}

// Separate from the rollback transport. Each spectator has one pending
// frame; slow browsers skip frames instead of delaying the fight.
type feed struct {
	mu        sync.Mutex
	id        string
	publisher *websocket.Conn
	grace     *time.Timer
	viewers   map[int]chan []byte
	changed   chan struct{}
	done      chan struct{}
}

func newFeed() *feed {
	return &feed{id: rand.Text(), viewers: make(map[int]chan []byte), changed: make(chan struct{}, 1), done: make(chan struct{})}
}

func (f *feed) stop() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.done:
		return
	default:
		close(f.done)
		if f.grace != nil {
			f.grace.Stop()
		}
	}
	if f.publisher != nil {
		f.publisher.SetDeadline(time.Now())
	}
}

func (f *feed) notify() {
	select {
	case f.changed <- struct{}{}:
	default:
	}
}

func (f *feed) live() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.done:
		return false
	default:
		return f.publisher != nil || f.grace != nil
	}
}

func (f *feed) push(frame []byte) bool {
	if len(frame) > 128*1024 {
		return false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(frame))
	if err != nil || cfg.Width > 640 || cfg.Height > 480 {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, frames := range f.viewers {
		select {
		case <-frames:
		default:
		}
		select {
		case frames <- frame:
		default:
		}
	}
	return true
}

// Allow half a frame of jitter without saving credit for a burst.
func acceptPicture(next *time.Time, now time.Time) bool {
	const interval = time.Second / 30
	if now.Before(*next) {
		return false
	}
	if now.Sub(*next) > interval/2 {
		*next = now.Add(-interval / 2)
	}
	*next = next.Add(interval)
	return true
}

func (f *feed) publish(c *websocket.Conn) {
	f.mu.Lock()
	select {
	case <-f.done:
		f.mu.Unlock()
		return
	default:
	}
	if f.publisher != nil || (f.grace != nil && !f.grace.Stop()) {
		f.mu.Unlock()
		return
	}
	f.grace = nil
	f.publisher = c
	f.notify()
	f.mu.Unlock()
	// Keep existing viewers for a brief publisher reconnect. A match
	// ending or consent being revoked still closes the feed immediately.
	left, sent := make(chan struct{}), make(chan struct{})
	defer func() {
		close(left)
		c.SetDeadline(time.Now())
		<-sent
		f.mu.Lock()
		defer f.mu.Unlock()
		f.publisher = nil
		select {
		case <-f.done:
		default:
			f.grace = time.AfterFunc(9*time.Second, f.stop)
		}
	}()
	c.MaxPayloadBytes = 128 * 1024
	// The publisher captures the game canvas only while someone is watching.
	go func() {
		defer close(sent)
		for {
			select {
			case <-left:
				return
			case <-f.done:
				return
			case <-f.changed:
				f.mu.Lock()
				count := len(f.viewers)
				f.mu.Unlock()
				c.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if websocket.JSON.Send(c, count) != nil {
					c.SetReadDeadline(time.Now())
					return
				}
			}
		}
	}()
	var next time.Time
	for {
		var data []byte
		if websocket.Message.Receive(c, &data) != nil {
			return
		}
		if acceptPicture(&next, time.Now()) && !f.push(data) {
			f.stop()
			return
		}
	}
}

func (f *feed) remove(id int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ch := f.viewers[id]; ch != nil {
		delete(f.viewers, id)
		close(ch)
		f.notify()
	}
}

func (f *feed) subscribe(c *websocket.Conn, id int) {
	f.mu.Lock()
	if len(f.viewers) >= 8 || f.viewers[id] != nil {
		f.mu.Unlock()
		return
	}
	frames := make(chan []byte, 1)
	f.viewers[id] = frames
	f.notify()
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		if f.viewers[id] == frames {
			delete(f.viewers, id)
			f.notify()
		}
		f.mu.Unlock()
	}()
	// A spectator may only receive frames. Close on data or disconnect.
	c.MaxPayloadBytes = 64
	left := make(chan struct{})
	go func() {
		var data []byte
		websocket.Message.Receive(c, &data)
		close(left)
	}()
	for {
		select {
		case <-f.done:
			c.SetWriteDeadline(time.Now().Add(time.Second))
			websocket.Message.Send(c, "ended")
			return
		case <-left:
			return
		case frame, open := <-frames:
			if !open {
				return
			}
			c.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if websocket.Message.Send(c, frame) != nil {
				return
			}
		}
	}
}

func (s *playtest) broadcasts(v *viewer, now time.Time) []broadcast {
	var live []broadcast
	for _, p := range s.rooms {
		if p.feed == nil || !isActive(p, now) || p.members[0] == v || p.members[1] == v || !p.feed.live() {
			continue
		}
		live = append(live, broadcast{p.feed.id, p.members[0].stats.Player, p.members[1].stats.Player})
	}
	sort.Slice(live, func(i, j int) bool { return live[i].P1 < live[j].P1 })
	return live
}

func (s *playtest) watch(w http.ResponseWriter, r *http.Request, v *viewer) {
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	var f *feed
	var publish bool
	var expires time.Time
	for _, p := range s.rooms {
		if !isActive(p, time.Now()) || p.feed == nil || p.feed.id != id || p.members[1] == v {
			continue
		}
		publish = p.members[0] == v
		if publish != (r.URL.Query().Get("publish") == "1") {
			continue
		}
		f, expires = p.feed, p.expires
		if s.until.Before(expires) {
			expires = s.until
		}
		break
	}
	player := v.stats.Player
	s.mu.Unlock()
	if f == nil {
		http.NotFound(w, r)
		return
	}
	websocket.Handler(func(c *websocket.Conn) {
		c.SetDeadline(expires)
		if publish {
			f.publish(c)
		} else {
			f.subscribe(c, player)
		}
	}).ServeHTTP(w, r)
}
