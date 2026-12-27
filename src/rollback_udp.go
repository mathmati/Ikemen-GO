//go:build !js || !webnet

package main

import (
	"fmt"
	"log"
	"net"
	"os"

	ggpo "github.com/ikemen-engine/ggpo"
)

const rollbackUsesUDP = true

func (nc *NetConnection) startConnection(host string, port int) error {
	if host == "" {
		return nc.Accept(port)
	}
	nc.Connect(host, port)
	return nil
}

func (rs *RollbackSystem) syncTimeoutError() error {
	return fmt.Errorf("Timed out establishing rollback connection to %s (local UDP port %d).\nCheck UDP forwarding and firewall settings on both peers.",
		net.JoinHostPort(rs.session.remoteIp, fmt.Sprint(rs.netConnection.rollbackRemotePort)), rs.netConnection.rollbackLocalPort)
}

func (rs *RollbackSystem) startPeer(nc *NetConnection) error {
	// Use the actual TCP peer address (also resolves client-side hostnames).
	remoteIP := nc.conn.RemoteAddr().(*net.TCPAddr).IP
	localIP := nc.conn.LocalAddr().(*net.TCPAddr).IP
	if remoteIP.To4() == nil {
		return Error("Rollback currently requires an IPv4 peer address")
	}

	localPort := nc.rollbackLocalPort
	remotePort := nc.rollbackRemotePort

	if localPort < 1 || localPort > 65535 || remotePort < 1 || remotePort > 65535 {
		return Error("Rollback UDP ports were not negotiated")
	}

	// A local/proxy peer needs different UDP ports or packets loop back into our own rollback socket.
	if (remoteIP.IsLoopback() || remoteIP.Equal(localIP)) && localPort == remotePort {
		return fmt.Errorf("Cannot use UDP port %d for both rollback players on the same machine.\nUse 127.0.0.1 for automatic guest port selection, or configure different Rollback.Port values.", localPort)
	}

	rs.session.remoteIp = remoteIP.String()
	log.Printf("Rollback startup: TCP local=%s peer=%s; UDP local=0.0.0.0:%d peer=%s",
		nc.conn.LocalAddr(), nc.conn.RemoteAddr(), localPort,
		net.JoinHostPort(rs.session.remoteIp, fmt.Sprint(remotePort)))
	var err error
	if rs.session.host != "" {
		// Initialize client as P2
		err = rs.session.InitP2(2, localPort, remotePort, rs.session.remoteIp)
		rs.session.playerNo = 2
	} else {
		// Initialize host as P1
		err = rs.session.InitP1(2, localPort, remotePort, rs.session.remoteIp)
		rs.session.playerNo = 1
	}
	if err != nil {
		return fmt.Errorf("Cannot start rollback on UDP port %d: %w", localPort, err)
	}

	return nil
}

func (rs *RollbackSession) InitP1(numPlayers int, localPort int, remotePort int, remoteIp string) error {
	rs.setLogPlayer(1)
	if rs.config.GgpoLogsEnabled {
		logFileName := fmt.Sprintf("save/logs/Rollback-%s.log", rs.timestamp)
		f, err := os.OpenFile(logFileName, os.O_CREATE|os.O_RDWR, 0666)
		if err != nil {
			panic(err)
		}
		logger := log.New(f, "Logger:", log.Ldate|log.Ltime|log.Lshortfile)
		ggpo.EnableLogs()
		ggpo.SetLogger(logger)
	}

	var inputBits InputBits = 0
	var inputAxes [6]int8 = [6]int8{}
	var inputSize int = len(encodeInputs(inputBits)) + len(inputAxes)

	player := ggpo.NewLocalPlayer(20, 1)
	player2 := ggpo.NewRemotePlayer(20, 2, remoteIp, remotePort)
	rs.players = append(rs.players, player)
	rs.players = append(rs.players, player2)

	peer := ggpo.NewPeer(rs, localPort, numPlayers, inputSize)
	rs.backend = &peer

	if err := peer.InitializeConnection(); err != nil {
		return err
	}

	var handle ggpo.PlayerHandle
	result := peer.AddPlayer(&player, &handle)
	if result != nil {
		panic("panic")
	}
	rs.handles = append(rs.handles, handle)
	var handle2 ggpo.PlayerHandle
	result = peer.AddPlayer(&player2, &handle2)
	if result != nil {
		panic("panic")
	}
	rs.handles = append(rs.handles, handle2)
	rs.currentPlayer = int(handle)
	rs.currentPlayerHandle = handle
	rs.remotePlayerHandle = handle2

	peer.SetDisconnectTimeout(rs.config.DisconnectTimeout)
	peer.SetDisconnectNotifyStart(rs.config.DisconnectNotifyStart)
	peer.SetFrameDelay(handle, rs.config.FrameDelay)

	peer.Start()
	return nil
}

func (rs *RollbackSession) InitP2(numPlayers int, localPort int, remotePort int, remoteIp string) error {
	rs.setLogPlayer(2)
	if rs.config.GgpoLogsEnabled {
		logFileName := fmt.Sprintf("save/logs/Rollback-%s.log", rs.timestamp)
		f, err := os.OpenFile(logFileName, os.O_CREATE|os.O_RDWR, 0666)
		if err != nil {
			panic(err)
		}
		logger := log.New(f, "Logger:", log.Ldate|log.Ltime|log.Lshortfile)
		ggpo.EnableLogs()
		ggpo.SetLogger(logger)
	}

	var inputBits InputBits = 0
	var inputAxes [6]int8 = [6]int8{}
	var inputSize int = len(encodeInputs(inputBits)) + len(inputAxes)

	player := ggpo.NewRemotePlayer(20, 1, remoteIp, remotePort)
	player2 := ggpo.NewLocalPlayer(20, 2)
	rs.players = append(rs.players, player)
	rs.players = append(rs.players, player2)

	peer := ggpo.NewPeer(rs, localPort, numPlayers, inputSize)
	rs.backend = &peer

	if err := peer.InitializeConnection(); err != nil {
		return err
	}

	var handle ggpo.PlayerHandle
	result := peer.AddPlayer(&player, &handle)
	if result != nil {
		panic("panic")
	}
	rs.handles = append(rs.handles, handle)
	var handle2 ggpo.PlayerHandle
	result = peer.AddPlayer(&player2, &handle2)
	if result != nil {
		panic("panic")
	}
	rs.handles = append(rs.handles, handle2)
	rs.currentPlayer = int(handle2)
	rs.currentPlayerHandle = handle2
	rs.remotePlayerHandle = handle

	peer.SetDisconnectTimeout(rs.config.DisconnectTimeout)
	peer.SetDisconnectNotifyStart(rs.config.DisconnectNotifyStart)
	peer.SetFrameDelay(handle2, rs.config.FrameDelay)

	peer.Start()
	return nil
}
