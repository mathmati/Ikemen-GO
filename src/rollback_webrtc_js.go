//go:build js && webnet

package main

import (
	"errors"
	"io"
	"net"
	"sync"
	"syscall/js"

	"github.com/ikemen-engine/ggpo"
	"github.com/ikemen-engine/ggpo/transport/webrtc"
)

const rollbackUsesUDP = false

// Keep packet boundaries for GGPO. The separate reliable channel is presented
// to the existing pre-match and loading code as a stream with deadlines.
type rtcChannel struct {
	bridge  js.Value
	packets chan []byte
	closed  chan struct{}
	once    sync.Once
	receive js.Func
}

func (nc *NetConnection) openRTCChannel(name string) (*rtcChannel, error) {
	session := js.Global().Get("__ikemenPeer")
	if !session.Truthy() {
		return nil, errors.New("start a match from the local WebRTC lobby")
	}
	bridge := session.Get(name)
	c := &rtcChannel{bridge: bridge, packets: make(chan []byte, 256), closed: make(chan struct{})}
	c.receive = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			nc.st.Store(NS_Error)
			c.Close()
			return nil
		}
		data := args[0]
		b := make([]byte, data.Get("byteLength").Int())
		js.CopyBytesToGo(b, data)
		select {
		case c.packets <- b:
		default:
			// Never block a browser callback or discard part of a reliable stream.
			nc.st.Store(NS_Error)
			c.Close()
		}
		return nil
	})
	bridge.Call("listen", c.receive)
	return c, nil
}

func (c *rtcChannel) Read(buf []byte) (int, error) {
	select {
	case b := <-c.packets:
		if len(b) > len(buf) {
			return 0, io.ErrShortBuffer
		}
		return copy(buf, b), nil
	case <-c.closed:
		return 0, io.EOF
	}
}

func (c *rtcChannel) Write(buf []byte) (int, error) {
	select {
	case <-c.closed:
		return 0, io.ErrClosedPipe
	default:
	}
	b := js.Global().Get("Uint8Array").New(len(buf))
	js.CopyBytesToJS(b, buf)
	if !c.bridge.Call("send", b).Bool() {
		return 0, io.ErrClosedPipe
	}
	return len(buf), nil
}

func (c *rtcChannel) Close() error {
	c.once.Do(func() {
		close(c.closed)
		c.bridge.Call("listen", js.Null())
		c.receive.Release()
	})
	return nil
}

func (nc *NetConnection) startConnection(host string, _ int) error {
	control, err := nc.openRTCChannel("control")
	if err != nil {
		return err
	}
	nc.host = host == ""
	nc.locIn, nc.remIn = 0, 1
	if !nc.host {
		nc.locIn, nc.remIn = 1, 0
	}
	local, stream := net.Pipe()
	nc.conn = local
	// Stream writes may exceed one RTC message. Both directions close together.
	SafeGo(func() {
		defer stream.Close()
		defer control.Close()
		_, _ = io.CopyBuffer(control, stream, make([]byte, 16384))
	})
	SafeGo(func() {
		defer stream.Close()
		defer control.Close()
		_, _ = io.CopyBuffer(stream, control, make([]byte, 16384))
	})
	return nil
}

func (rs *RollbackSystem) syncTimeoutError() error {
	return errors.New("timed out synchronizing the WebRTC match")
}

// Report completed restores separately from the saved simulation state.
type browserSession struct {
	*RollbackSession
	view js.Value
}

func (s *browserSession) LoadGameState(id int) {
	s.RollbackSession.LoadGameState(id)
	s.view.Call("rewound")
}

func (s *browserSession) OnEvent(event *ggpo.Event) {
	if event.Code == ggpo.EventCodeRunning {
		s.view.Call("playing")
	} else if event.Code == ggpo.EventCodeDesync || event.Code == ggpo.EventCodeDisconnectedFromPeer {
		s.view.Call("interrupted")
	}
	s.RollbackSession.OnEvent(event)
}

func (rs *RollbackSystem) startPeer(nc *NetConnection) error {
	channel, err := nc.openRTCChannel("rollback")
	if err != nil {
		return err
	}
	r := rs.session
	r.playerNo = 1
	if !nc.host {
		r.playerNo = 2
	}
	r.setLogPlayer(r.playerNo)
	remote := 3 - r.playerNo
	tr := webrtc.NewTransport()
	tr.AddPeer(ggpo.PlayerHandle(remote), channel)
	session := &browserSession{r, js.Global().Get("__ikemenPeer")}
	peer := ggpo.NewPeer(session, 2, len(encodeInputs(0))+len(rs.ggpoAnalogInputs[0]))
	if err := peer.InitializeTransport(tr); err != nil {
		tr.Close()
		return err
	}
	r.backend = &peer
	r.players[r.playerNo-1] = ggpo.NewLocalPlayer(20, r.playerNo)
	r.players[remote-1] = ggpo.NewRemotePlayer(20, remote, ggpo.PlayerHandle(remote))
	for i := range r.players {
		if err := peer.AddPlayer(&r.players[i], &r.handles[i]); err != nil {
			tr.Close()
			return err
		}
	}
	r.currentPlayerHandle = r.handles[r.playerNo-1]
	r.currentPlayer = int(r.currentPlayerHandle)
	r.remotePlayerHandle = r.handles[remote-1]
	if err := peer.SetDisconnectTimeout(r.config.DisconnectTimeout); err != nil {
		return err
	}
	if err := peer.SetDisconnectNotifyStart(r.config.DisconnectNotifyStart); err != nil {
		return err
	}
	if err := peer.SetFrameDelay(r.currentPlayerHandle, r.config.FrameDelay); err != nil {
		return err
	}
	peer.Start()
	return nil
}
