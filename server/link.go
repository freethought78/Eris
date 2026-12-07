package main

// The introducer (DESIGN.md 16.23, step A): friends reach a server at home
// with no port forwarding.
//
//   - The introducer (`eris-server -introducer`, on a public machine: it
//     shares the server's STUN port, UDP 7300 by default)
//     keeps, for each server registered with it, the outside address its
//     router gave it, and introduces friends' apps to it: each side learns
//     the other's outside address and both send at once ("hole punching").
//     It carries nothing else.
//   - A server at home (linkHost) registers every 20 seconds, signed with
//     its certificate's key (so nobody else can register its fingerprint),
//     punches back when introduced, and takes QUIC connections on the same
//     UDP port. Each QUIC stream is one connection to the server, handed to
//     it with the friend's real address (never as a local one).
//   - A friend's app runs `eris-server -link FINGERPRINT -via INTRODUCER`
//     (runLink): it asks to be introduced, punches, connects over QUIC
//     (checking the server's certificate against the fingerprint) and
//     offers a local TCP port; the app connects there as it would to the
//     server, its own TLS inside, untouched.
//
// Control packets start with a zero byte (QUIC's packets never do), then
// "eris" and a little JSON.

import (
	"bufio"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

const (
	linkMagic = "\x00eris"
	linkALPN  = "eris-link"
	// A server keeps its router's way to the introducer open with a 2-byte
	// heartbeat every 20 s (routers forget a quiet way after 30-60 s), and
	// registers in full (its certificate, signed) every 15 minutes, or when
	// the introducer doesn't know the address a heartbeat came from. The
	// introducer's cost per server: about 2.6 bytes a second and ~250 bytes
	// of memory (DESIGN.md 16.23: the owner's VPS is kept slim).
	linkBeatEvery = 20 * time.Second
	linkRegEvery  = 15 * time.Minute
	linkForget    = 90 * time.Second // an introducer forgets a server whose heartbeats stopped
	linkBeat      = "\x00k"
	streamServer  = 'h' // a tunnel stream for the server itself
	streamTurn    = 't' // one for the call's relay (turn.go)
	linkPunches   = 8
	linkPunchGap  = 80 * time.Millisecond
	// Eris's own introducer, on the owner's server (DESIGN.md 16.23).
	defaultIntroducer = "ft.erischat.net:7300"
)

type linkMsg struct {
	T    string `json:"t"`                // reg, ok, find, at, knock, punch, err
	ID   string `json:"id,omitempty"`     // a server's certificate fingerprint
	Cert []byte `json:"cert,omitempty"`   // reg: the server's certificate (DER)
	TS   int64  `json:"ts,omitempty"`     // reg: when (Unix seconds)
	Sig  []byte `json:"sig,omitempty"`    // reg: signed with the certificate's key
	Addr string `json:"addr,omitempty"`   // ok: yours; at: the server's; knock: the friend's
	Ckie string `json:"cookie,omitempty"` // find: the introducer's proof you're at your address
	Err  string `json:"err,omitempty"`
}

func linkEncode(m linkMsg) []byte {
	b, _ := json.Marshal(m)
	return append([]byte(linkMagic), b...)
}

func linkDecode(b []byte) (linkMsg, bool) {
	var m linkMsg
	if !strings.HasPrefix(string(b), linkMagic) || json.Unmarshal(b[len(linkMagic):], &m) != nil {
		return m, false
	}
	return m, true
}

func certFingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func regText(id string, ts int64) []byte { return []byte(fmt.Sprintf("eris-reg|%s|%d", id, ts)) }

// ---- the introducer ----

type introducer struct {
	secret  []byte // for return-address cookies
	mu      sync.Mutex
	servers map[string]introEntry // fingerprint -> where
	byAddr  map[string]string     // where -> fingerprint (heartbeats)
	asks    map[string][]time.Time
}

type introEntry struct {
	addr *net.UDPAddr
	at   time.Time
}

// startIntroducer: an introducer for the server's STUN port (stun.go
// passes it what isn't STUN), forgetting servers whose heartbeats stopped.
func startIntroducer() *introducer {
	in := newIntroducer()
	go func() {
		for range time.Tick(time.Minute) {
			in.sweep(time.Now())
		}
	}()
	return in
}

func newIntroducer() *introducer {
	secret := make([]byte, 32)
	rand.Read(secret)
	return &introducer{secret: secret, servers: map[string]introEntry{}, byAddr: map[string]string{}, asks: map[string][]time.Time{}}
}

func (in *introducer) sweep(now time.Time) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for id, e := range in.servers {
		if now.Sub(e.at) > linkForget {
			delete(in.servers, id)
			delete(in.byAddr, e.addr.String())
		}
	}
}

// beat: a heartbeat from addr; false when no server registered from there
// (it's then asked to register again: its router may have changed its
// outside address, or the introducer restarted).
func (in *introducer) beat(addr *net.UDPAddr, now time.Time) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	id, ok := in.byAddr[addr.String()]
	if !ok {
		return false
	}
	e := in.servers[id]
	e.at = now
	in.servers[id] = e
	return true
}

// tooMany: at most 30 packets in 10 s from one address (a server
// registers every 20 s; a friend asks a few times).
func (in *introducer) tooMany(ip string, now time.Time) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	keep := in.asks[ip][:0]
	for _, t := range in.asks[ip] {
		if now.Sub(t) < 10*time.Second {
			keep = append(keep, t)
		}
	}
	in.asks[ip] = append(keep, now)
	if len(in.asks) > 10000 { // forget idle senders now and then
		for k, v := range in.asks {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Minute {
				delete(in.asks, k)
			}
		}
	}
	return len(in.asks[ip]) > 30
}

// serve: an introducer on a socket of its own (tests).
func (in *introducer) serve(pc net.PacketConn) {
	buf := make([]byte, 4096)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if ua, ok := from.(*net.UDPAddr); ok {
			in.packet(pc, buf[:n], ua)
		}
	}
}

// packet answers one packet from ua.
func (in *introducer) packet(pc net.PacketConn, b []byte, ua *net.UDPAddr) {
	now := time.Now()
	if string(b) == linkBeat { // (before the rate limit: every home server sends them)
		// An unknown one is answered within the rate limit only: senders can be
		// faked, and the answer is bigger than the heartbeat.
		if !in.beat(ua, now) && !in.tooMany(ua.IP.String(), now) {
			pc.WriteTo(linkEncode(linkMsg{T: "who"}), ua)
		}
		return
	}
	if in.tooMany(ua.IP.String(), now) {
		return
	}
	m, ok := linkDecode(b)
	if !ok {
		return
	}
	for _, out := range in.handle(m, ua, now) {
		pc.WriteTo(out.b, out.to)
	}
}

type linkOut struct {
	to *net.UDPAddr
	b  []byte
}

// handle answers one packet (what to send, and to whom).
func (in *introducer) handle(m linkMsg, from *net.UDPAddr, now time.Time) []linkOut {
	reply := func(r linkMsg) []linkOut { return []linkOut{{from, linkEncode(r)}} }
	switch m.T {
	case "reg":
		if err := checkReg(m, now); err != nil {
			return reply(linkMsg{T: "err", Err: err.Error()})
		}
		in.mu.Lock()
		if old, ok := in.servers[m.ID]; ok {
			delete(in.byAddr, old.addr.String())
		}
		in.servers[m.ID] = introEntry{from, now}
		in.byAddr[from.String()] = m.ID
		in.mu.Unlock()
		return reply(linkMsg{T: "ok", Addr: from.String()})
	case "find":
		// The asker proves it's really at its address (a cookie only it could
		// have received) before anyone is told about it: otherwise a faked
		// sender could aim the introducer's answer and the server's punches at
		// someone else.
		if !in.cookieOK(m.Ckie, from, now) {
			return reply(linkMsg{T: "cookie", Ckie: in.cookie(from, now.Unix()/60)})
		}
		in.mu.Lock()
		e, ok := in.servers[m.ID]
		in.mu.Unlock()
		if !ok || now.Sub(e.at) > linkForget {
			return reply(linkMsg{T: "err", ID: m.ID, Err: "that server isn't registered here (it may be off)"})
		}
		return []linkOut{
			{from, linkEncode(linkMsg{T: "at", ID: m.ID, Addr: e.addr.String()})},
			{e.addr, linkEncode(linkMsg{T: "knock", Addr: from.String()})},
		}
	}
	return nil
}

// cookie: proof of an address for a minute or two (HMAC of the address and
// the minute).
func (in *introducer) cookie(addr *net.UDPAddr, minute int64) string {
	mac := hmac.New(sha256.New, in.secret)
	fmt.Fprintf(mac, "%s|%d", addr.String(), minute)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

func (in *introducer) cookieOK(c string, addr *net.UDPAddr, now time.Time) bool {
	m := now.Unix() / 60
	return c != "" && (hmac.Equal([]byte(c), []byte(in.cookie(addr, m))) || hmac.Equal([]byte(c), []byte(in.cookie(addr, m-1))))
}

// checkReg: the certificate is the fingerprint's, the time is now, and the
// signature is the certificate's key's.
func checkReg(m linkMsg, now time.Time) error {
	if certFingerprint(m.Cert) != m.ID {
		return errors.New("the certificate isn't that fingerprint's")
	}
	if d := now.Unix() - m.TS; d > 120 || d < -120 {
		return errors.New("the registration's time is off (is the clock right?)")
	}
	cert, err := x509.ParseCertificate(m.Cert)
	if err != nil {
		return err
	}
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return errors.New("not an Eris certificate")
	}
	sum := sha256.Sum256(regText(m.ID, m.TS))
	if !ecdsa.VerifyASN1(pub, sum[:], m.Sig) {
		return errors.New("the signature doesn't match")
	}
	return nil
}

// ---- a server at home ----

type linkHost struct {
	tr     *quic.Transport
	via    string
	cert   tls.Certificate
	id     string
	conns  chan net.Conn // the friends' connections, for the server
	regNow chan struct{} // the introducer asked us to register again
	turn   *tunnelTurn   // the call's relay for friends coming this way (turn.go), or nil
	mu     sync.Mutex
	public string // our outside address, as the introducer sees it
	err    string
	at     time.Time // last answer from the introducer
}

// startLinkHost registers with the introducer at via and takes friends'
// connections on UDP port.
func startLinkHost(port int, via string, cert tls.Certificate, id string) (*linkHost, error) {
	pc, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	h := &linkHost{tr: &quic.Transport{Conn: pc}, via: via, cert: cert, id: id, conns: make(chan net.Conn), regNow: make(chan struct{}, 1)}
	ln, err := h.tr.Listen(&tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{linkALPN}, MinVersion: tls.VersionTLS13},
		&quic.Config{KeepAlivePeriod: 15 * time.Second, MaxIdleTimeout: time.Minute})
	if err != nil {
		pc.Close()
		return nil, err
	}
	go h.accept(ln)
	go h.control()
	go h.register()
	log.Printf("introducer: registering with %s (friends whose router or ours blocks the way come in through UDP %d)", via, port)
	return h, nil
}

// register: in full now and every linkRegEvery (or when asked), a
// heartbeat in between.
func (h *linkHost) register() {
	beat := time.NewTicker(linkBeatEvery)
	defer beat.Stop()
	full := time.Time{}
	for {
		if time.Since(full) >= linkRegEvery {
			if err := h.sendReg(); err != nil {
				h.mu.Lock()
				h.err = err.Error()
				h.mu.Unlock()
			}
			full = time.Now()
		} else if to, err := net.ResolveUDPAddr("udp4", h.via); err == nil {
			h.tr.WriteTo([]byte(linkBeat), to)
		}
		select {
		case <-beat.C:
		case <-h.regNow:
			full = time.Time{}
		}
	}
}

func (h *linkHost) sendReg() error {
	to, err := net.ResolveUDPAddr("udp4", h.via)
	if err != nil {
		return fmt.Errorf("can't find the introducer %s: %v", h.via, err)
	}
	ts := time.Now().Unix()
	sum := sha256.Sum256(regText(h.id, ts))
	signer, ok := h.cert.PrivateKey.(crypto.Signer)
	if !ok {
		return errors.New("the certificate's key can't sign")
	}
	sig, err := signer.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		return err
	}
	_, err = h.tr.WriteTo(linkEncode(linkMsg{T: "reg", ID: h.id, Cert: h.cert.Certificate[0], TS: ts, Sig: sig}), to)
	return err
}

// control reads the introducer's answers (and friends' punches).
func (h *linkHost) control() {
	buf := make([]byte, 2048)
	for {
		n, from, err := h.tr.ReadNonQUICPacket(context.Background(), buf)
		if err != nil {
			return
		}
		m, ok := linkDecode(buf[:n])
		if !ok {
			continue
		}
		switch m.T {
		case "ok":
			h.mu.Lock()
			first := h.public == ""
			h.public, h.err, h.at = m.Addr, "", time.Now()
			h.mu.Unlock()
			if first {
				log.Printf("introducer: registered; the outside sees this server at %s", m.Addr)
			}
		case "err":
			h.mu.Lock()
			h.err = m.Err
			h.mu.Unlock()
		case "who": // the introducer doesn't know us (any more): register in full
			select {
			case h.regNow <- struct{}{}:
			default:
			}
		case "knock": // a friend is coming: open our router's way to them
			log.Printf("introducer: a friend at %s is coming", m.Addr)
			if to, err := net.ResolveUDPAddr("udp", m.Addr); err == nil {
				go punch(h.tr, to)
			}
		}
		_ = from
	}
}

func punch(tr *quic.Transport, to *net.UDPAddr) {
	b := linkEncode(linkMsg{T: "punch"})
	for i := 0; i < linkPunches; i++ {
		tr.WriteTo(b, to)
		time.Sleep(linkPunchGap)
	}
}

func (h *linkHost) accept(ln *quic.Listener) {
	for {
		c, err := ln.Accept(context.Background())
		if err != nil {
			return
		}
		go func() {
			for {
				s, err := c.AcceptStream(context.Background())
				if err != nil {
					return
				}
				go func() {
					// Each stream says first what it's for: the server, or the call's relay.
					kind := make([]byte, 1)
					s.SetReadDeadline(time.Now().Add(10 * time.Second))
					if _, err := io.ReadFull(s, kind); err != nil {
						s.CancelRead(0)
						s.Close()
						return
					}
					s.SetReadDeadline(time.Time{})
					sc := &streamConn{s: s, local: h.tr.Conn.LocalAddr(), remote: c.RemoteAddr()}
					switch {
					case kind[0] == streamServer:
						h.conns <- sc
					case kind[0] == streamTurn && h.turn != nil:
						h.turn.take(sc)
					default:
						sc.Close()
					}
				}()
			}
		}()
	}
}

// publicIP: this PC's outside address as the introducer saw it ("" until
// it answered).
func (h *linkHost) publicIP() string {
	if h == nil {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	host, _, err := net.SplitHostPort(h.public)
	if err != nil || addrKind(host) != "public" {
		return ""
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// status: for the Host panel.
func (h *linkHost) status() map[string]any {
	if h == nil {
		return map[string]any{"on": false}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ok := !h.at.IsZero() && time.Since(h.at) < linkRegEvery+time.Minute
	return map[string]any{"on": true, "via": h.via, "registered": ok, "public": h.public, "error": h.err}
}

// streamConn is one QUIC stream as a connection, with the friend's address.
type streamConn struct {
	s             *quic.Stream
	local, remote net.Addr
}

func (c *streamConn) Read(b []byte) (int, error)         { return c.s.Read(b) }
func (c *streamConn) Write(b []byte) (int, error)        { return c.s.Write(b) }
func (c *streamConn) Close() error                       { c.s.CancelRead(0); return c.s.Close() }
func (c *streamConn) LocalAddr() net.Addr                { return c.local }
func (c *streamConn) RemoteAddr() net.Addr               { return c.remote }
func (c *streamConn) SetDeadline(t time.Time) error      { return c.s.SetDeadline(t) }
func (c *streamConn) SetReadDeadline(t time.Time) error  { return c.s.SetReadDeadline(t) }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return c.s.SetWriteDeadline(t) }

// mergeListener: the server's TCP listener, and the friends' connections
// through the introducer, as one.
type mergeListener struct {
	net.Listener
	extra <-chan net.Conn
	ch    chan net.Conn
	errc  chan error
	once  sync.Once
}

func mergeWith(ln net.Listener, extra <-chan net.Conn) net.Listener {
	if extra == nil {
		return ln
	}
	return &mergeListener{Listener: ln, extra: extra, ch: make(chan net.Conn), errc: make(chan error, 1)}
}

func (m *mergeListener) Accept() (net.Conn, error) {
	m.once.Do(func() {
		go func() {
			for {
				c, err := m.Listener.Accept()
				if err != nil {
					m.errc <- err
					return
				}
				m.ch <- c
			}
		}()
	})
	select {
	case c := <-m.ch:
		return c, nil
	case c := <-m.extra:
		return c, nil
	case err := <-m.errc:
		m.errc <- err
		return nil, err
	}
}

// ---- a friend's app ----

// runLink connects to the server with fingerprint id through the
// introducer at via, and offers it on a local TCP port, until stdin closes
// (the app that runs it stops). It says what happens as JSON lines.
func runLink(id, via, listen string) {
	say := func(m map[string]any) {
		b, _ := json.Marshal(m)
		fmt.Println(string(b))
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		say(map[string]any{"type": "error", "error": err.Error()})
		os.Exit(1)
	}
	host, _, _ := net.SplitHostPort(listen)
	tln, err := net.Listen("tcp", net.JoinHostPort(host, "0")) // the call's relay (turn.go)
	if err != nil {
		say(map[string]any{"type": "error", "error": err.Error()})
		os.Exit(1)
	}
	go func() { // the app is gone: so are we
		io.Copy(io.Discard, bufio.NewReader(os.Stdin))
		os.Exit(0)
	}()
	var mu sync.Mutex
	var conn *quic.Conn
	ready := make(chan struct{}, 1)
	go func() {
		backoff := time.Second
		for {
			c, err := linkDial(id, via)
			if err != nil {
				say(map[string]any{"type": "error", "error": err.Error()})
				time.Sleep(backoff)
				if backoff < 30*time.Second {
					backoff *= 2
				}
				continue
			}
			backoff = time.Second
			mu.Lock()
			conn = c
			mu.Unlock()
			say(map[string]any{"type": "ready", "port": ln.Addr().(*net.TCPAddr).Port, "turn": tln.Addr().(*net.TCPAddr).Port, "server": c.RemoteAddr().String()})
			select {
			case ready <- struct{}{}:
			default:
			}
			<-c.Context().Done()
			say(map[string]any{"type": "lost"})
		}
	}()
	carry := func(l net.Listener, kind byte) {
		for {
			tc, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer tc.Close()
				var c *quic.Conn
				for i := 0; i < 2; i++ {
					mu.Lock()
					c = conn
					mu.Unlock()
					if c != nil && c.Context().Err() == nil {
						break
					}
					select {
					case <-ready:
					case <-time.After(15 * time.Second):
					}
				}
				if c == nil {
					return
				}
				s, err := c.OpenStreamSync(context.Background())
				if err != nil {
					return
				}
				if _, err := s.Write([]byte{kind}); err != nil {
					return
				}
				go func() { io.Copy(s, tc); s.Close() }()
				io.Copy(tc, s)
				s.CancelRead(0)
			}()
		}
	}
	go carry(tln, streamTurn)
	carry(ln, streamServer)
}

// linkDial: introduced, punched, connected.
func linkDial(id, via string) (*quic.Conn, error) {
	to, err := net.ResolveUDPAddr("udp4", via)
	if err != nil {
		return nil, fmt.Errorf("can't find the introducer %s: %v", via, err)
	}
	pc, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	tr := &quic.Transport{Conn: pc}
	fail := func(err error) (*quic.Conn, error) { tr.Close(); pc.Close(); return nil, err }
	var at *net.UDPAddr
	buf := make([]byte, 2048)
	cookie := ""
	for try := 0; try < 5 && at == nil; try++ {
		tr.WriteTo(linkEncode(linkMsg{T: "find", ID: id, Ckie: cookie}), to)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second+time.Duration(try)*time.Second)
		for at == nil {
			n, _, err := tr.ReadNonQUICPacket(ctx, buf)
			if err != nil {
				break
			}
			m, ok := linkDecode(buf[:n])
			if !ok {
				continue
			}
			if m.T == "err" {
				cancel()
				return fail(errors.New("introducer: " + m.Err))
			}
			if m.T == "at" && m.ID == id {
				at, _ = net.ResolveUDPAddr("udp", m.Addr)
			}
			if m.T == "cookie" && cookie == "" { // ask again, with the proof
				cookie = m.Ckie
				try--
				break
			}
		}
		cancel()
	}
	if at == nil {
		return fail(fmt.Errorf("no answer from the introducer %s", via))
	}
	go punch(tr, at)
	tlsConf := &tls.Config{
		InsecureSkipVerify: true, // checked below, against the join link's fingerprint
		NextProtos:         []string{linkALPN},
		MinVersion:         tls.VersionTLS13,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 || certFingerprint(raw[0]) != id {
				return errors.New("the server's certificate isn't the one in the join link")
			}
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	c, err := tr.Dial(ctx, at, tlsConf, &quic.Config{KeepAlivePeriod: 15 * time.Second, MaxIdleTimeout: time.Minute})
	if err != nil {
		return fail(fmt.Errorf("couldn't get through to the server at %s (both routers may be strict): %v", at, err))
	}
	return c, nil
}
