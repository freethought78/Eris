package main

// Voice through the introducer (DESIGN.md 16.23, step B). A friend who
// reaches this server through an introducer (link.go) can't send the call's
// sound to LiveKit's UDP port: this server's router turns it away. So the
// call goes through a TURN relay inside this server, which the friend
// reaches only through the tunnel: their app sends the call over TCP into
// the tunnel, and the relay passes it to LiveKit on this PC. Nothing runs
// on any other machine; there is no TCP port for it at all (it takes only
// the tunnel's connections), and it relays only to this PC's own addresses
// (LiveKit), so it can't be used to reach anything else.

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v4"
)

type tunnelTurn struct {
	srv    *turn.Server
	ln     *connListener
	secret string
}

// connListener: connections handed in (the tunnel's), as a net.Listener.
type connListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *connListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *connListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *connListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

// startTunnelTurn: the relay, its relayed sockets on relayIP (this PC's
// address, where LiveKit listens).
func startTunnelTurn(relayIP net.IP) (*tunnelTurn, error) {
	b := make([]byte, 24)
	rand.Read(b)
	t := &tunnelTurn{ln: &connListener{ch: make(chan net.Conn), closed: make(chan struct{})}, secret: hex.EncodeToString(b)}
	lf := logging.NewDefaultLoggerFactory()
	lf.DefaultLogLevel = logging.LogLevelError
	own := func(ip net.IP) bool { // only this PC's own addresses
		if ip.IsLoopback() {
			return true
		}
		addrs, _ := net.InterfaceAddrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return true
			}
		}
		return false
	}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:         "eris",
		AuthHandler:   turn.LongTermTURNRESTAuthHandler(t.secret, lf.NewLogger("turn")),
		LoggerFactory: lf,
		ListenerConfigs: []turn.ListenerConfig{{
			Listener:              t.ln,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{RelayAddress: relayIP, Address: "0.0.0.0"},
			PermissionHandler:     func(_ net.Addr, peer net.IP) bool { return own(peer) },
		}},
	})
	if err != nil {
		return nil, err
	}
	t.srv = srv
	return t, nil
}

// take: one of the tunnel's connections, for the relay.
func (t *tunnelTurn) take(c net.Conn) {
	select {
	case t.ln.ch <- c:
	case <-t.ln.closed:
		c.Close()
	}
}

// creds: a member's relay name and password, good for 12 hours.
func (t *tunnelTurn) creds(member string) (string, string) {
	u, p, _ := turn.GenerateLongTermTURNRESTCredentials(t.secret, member, 12*time.Hour)
	return u, p
}

func (t *tunnelTurn) close() {
	if t != nil {
		t.srv.Close()
	}
}
