package main

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestStunAnswer(t *testing.T) {
	req := make([]byte, 20)
	binary.BigEndian.PutUint16(req[0:], 0x0001)
	binary.BigEndian.PutUint32(req[4:], stunCookie)
	copy(req[8:], "abcdefghijkl")
	from := &net.UDPAddr{IP: net.ParseIP("203.0.113.7"), Port: 54321}
	resp := stunAnswer(req, from)
	if resp == nil || binary.BigEndian.Uint16(resp[0:]) != 0x0101 || string(resp[8:20]) != "abcdefghijkl" {
		t.Fatalf("bad response %x", resp)
	}
	port := binary.BigEndian.Uint16(resp[26:]) ^ uint16(stunCookie>>16)
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, binary.BigEndian.Uint32(resp[28:])^stunCookie)
	if port != 54321 || !ip.Equal(from.IP) {
		t.Fatalf("got %s:%d", ip, port)
	}
	if stunAnswer([]byte("GET / HTTP/1.1\r\n\r\n"), from) != nil {
		t.Fatal("answered something that isn't STUN")
	}
}

// Over a real socket, as a browser or the helper asks.
func TestStunServe(t *testing.T) {
	l, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	port := l.LocalAddr().(*net.UDPAddr).Port
	l.Close()
	stunServe(port, nil)
	c, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := make([]byte, 20)
	binary.BigEndian.PutUint16(req[0:], 0x0001)
	binary.BigEndian.PutUint32(req[4:], stunCookie)
	c.Write(req)
	buf := make([]byte, 100)
	n, err := c.Read(buf)
	if err != nil || n != 32 {
		t.Fatalf("read %d %v", n, err)
	}
	if got := int(binary.BigEndian.Uint16(buf[26:]) ^ uint16(stunCookie>>16)); got != c.LocalAddr().(*net.UDPAddr).Port {
		t.Fatalf("port %d", got)
	}
}
