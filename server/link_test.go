package main

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// The introducer on this PC: a server registers (signed), a friend is
// introduced and connects through QUIC, and its connection reaches the
// server with the friend's address; a registration that isn't the
// certificate's owner is refused, and an unknown server is said so.
func TestIntroducer(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	in := newIntroducer()
	go stunAnswers(pc.(*net.UDPConn), in)
	via := pc.LocalAddr().String()

	cert, id, err := loadCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := startLinkHost(0, via, cert, id)
	if err != nil {
		t.Fatal(err)
	}
	// Registered: the introducer answered.
	deadline := time.Now().Add(5 * time.Second)
	for h.status()["registered"] != true && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if h.status()["registered"] != true {
		t.Fatalf("not registered: %v", h.status())
	}
	// The server echoes a line on each friend's connection, and says who it's from.
	go func() {
		for c := range h.conns {
			go func(c net.Conn) {
				line, _ := bufio.NewReader(c).ReadString('\n')
				c.Write([]byte(c.RemoteAddr().String() + " " + line))
				c.Close()
			}(c)
		}
	}()
	c, err := linkDial(id, via)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.Write([]byte{streamServer})
	s.Write([]byte("hello\n"))
	got, _ := bufio.NewReader(s).ReadString('\n')
	if !strings.HasSuffix(got, " hello\n") || strings.HasPrefix(got, "127.0.0.1:"+strings.Split(via, ":")[1]) {
		t.Fatalf("through the tunnel: %q", got)
	}
	from, _, _ := net.SplitHostPort(strings.Fields(got)[0])
	if from != "127.0.0.1" { // the friend's own address (here, this PC), not the server's own listener
		t.Fatalf("the connection came from %q", from)
	}

	// Heartbeats: known from where it registered; from anywhere else, it's
	// asked to register again; a server whose heartbeats stop is forgotten.
	in.mu.Lock()
	at := in.servers[id].addr
	in.mu.Unlock()
	if !in.beat(at, time.Now()) || in.beat(&net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 9}, time.Now()) {
		t.Fatal("heartbeats aren't matched to the registration's address")
	}
	in.sweep(time.Now().Add(2 * linkForget))
	if _, err := linkDial(id, via); err == nil {
		t.Fatal("a server whose heartbeats stopped is still introduced")
	}
	h.regNow <- struct{}{} // (as the introducer's "who" would)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		in.mu.Lock()
		_, back := in.servers[id]
		in.mu.Unlock()
		if back {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := linkDial(id, via); err != nil {
		t.Fatalf("registered again, but: %v", err)
	}

	// A faked sender gets only a cookie (to the address it claimed), and
	// nobody is told about it.
	victim := &net.UDPAddr{IP: net.IPv4(198, 51, 100, 7), Port: 4444}
	outs := in.handle(linkMsg{T: "find", ID: id}, victim, time.Now())
	if len(outs) != 1 || outs[0].to != victim {
		t.Fatalf("an unproven asker was introduced: %d packets", len(outs))
	}
	if m, _ := linkDecode(outs[0].b); m.T != "cookie" {
		t.Fatalf("an unproven asker got %q", m.T)
	}

	// Someone else's certificate under this fingerprint: refused.
	other, _, _ := loadCert(t.TempDir())
	if err := checkReg(linkMsg{T: "reg", ID: id, Cert: other.Certificate[0], TS: time.Now().Unix()}, time.Now()); err == nil {
		t.Fatal("a registration with another certificate was taken")
	}
	// The right certificate but no valid signature: refused.
	if err := checkReg(linkMsg{T: "reg", ID: id, Cert: cert.Certificate[0], TS: time.Now().Unix(), Sig: []byte("x")}, time.Now()); err == nil {
		t.Fatal("an unsigned registration was taken")
	}
	// A server nobody registered.
	if _, err := linkDial("nobody", via); err == nil || !strings.Contains(err.Error(), "isn't registered") {
		t.Fatalf("an unknown server: %v", err)
	}
	// A wrong fingerprint for a registered server's address can't be faked by the
	// server either: the friend checks the certificate.
	in.mu.Lock()
	in.servers["fake"] = in.servers[id]
	in.mu.Unlock()
	if _, err := linkDial("fake", via); err == nil {
		t.Fatal("a server whose certificate isn't the fingerprint was taken")
	}
}
