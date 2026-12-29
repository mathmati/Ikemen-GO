//go:build ignore

package main

import (
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/websocket"
)

// Both peers must confirm WebRTC. If either network blocks direct traffic,
// carry the existing GGPO, control and chat messages over this one pair.
type bridge struct {
	mu    sync.Mutex
	conn  [2]*websocket.Conn
	votes [2]chan string
	start [2]chan struct{}
	done  chan struct{}
	once  sync.Once

	requiresRelay atomic.Bool
}

func newBridge() *bridge {
	b := &bridge{done: make(chan struct{})}
	for i := range b.conn {
		b.votes[i] = make(chan string, 1)
		b.start[i] = make(chan struct{})
	}
	return b
}

func (b *bridge) finish() {
	b.once.Do(func() {
		close(b.done)
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, c := range b.conn {
			if c != nil {
				c.SetDeadline(time.Now())
			}
		}
	})
}

func (b *bridge) attach(c *websocket.Conn, side int) {
	other := 1 - side
	b.mu.Lock()
	if b.conn[side] != nil {
		b.mu.Unlock()
		return
	}
	b.conn[side] = c
	b.mu.Unlock()
	defer b.finish()
	c.MaxPayloadBytes = 16385
	c.SetDeadline(time.Now().Add(25 * time.Second))
	var choice string
	if err := websocket.Message.Receive(c, &choice); err != nil || (choice != "direct" && choice != "relay") {
		return
	}
	// One relay vote settles the transport while the peer may still be
	// polling for an offer or answer that will never arrive.
	if choice == "relay" {
		b.requiresRelay.Store(true)
	}
	b.votes[side] <- choice
	select {
	case peer := <-b.votes[other]:
		if peer == "relay" {
			choice = "relay"
		}
	case <-time.After(18 * time.Second):
		return
	case <-b.done:
		return
	}
	if err := websocket.Message.Send(c, choice); err != nil {
		return
	}
	close(b.start[side])
	select {
	case <-b.start[other]:
	case <-b.done:
		return
	case <-time.After(10 * time.Second):
		return
	}
	if choice == "direct" {
		return
	}
	peer := b.conn[other]
	c.SetDeadline(time.Now().Add(6 * time.Minute))
	var packet []byte
	window := time.Now()
	count := 0
	for {
		select {
		case <-b.done:
			return
		default:
		}
		if err := websocket.Message.Receive(c, &packet); err != nil {
			return
		}
		if len(packet) < 2 || packet[0] > 2 || len(packet) > [3]int{16385, 4097, 513}[packet[0]] {
			return
		}
		if time.Since(window) >= time.Second {
			count = 0
			window = time.Now()
		}
		count++
		if count > 640 {
			return
		}
		if err := websocket.Message.Send(peer, packet); err != nil {
			return
		}
	}
}
