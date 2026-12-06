package main

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"testing"
	"time"
)

// A PCP router (simulated): it maps the ports asked for, says its outside
// address, removes on a zero lifetime, and one that offers another port
// outside is reported, not used.
func TestPCP(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	var mu sync.Mutex
	offset := 0 // what it adds to the port asked for
	maps := map[uint16]bool{}
	mapped := func(p uint16) bool { mu.Lock(); defer mu.Unlock(); return maps[p] }
	go func() {
		buf := make([]byte, 1100)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 60 || buf[0] != 2 || buf[1] != 1 {
				continue
			}
			resp := make([]byte, 60)
			copy(resp, buf[:60])
			resp[1], resp[3] = 0x81, 0
			port := binary.BigEndian.Uint16(buf[40:])
			mu.Lock()
			if binary.BigEndian.Uint32(buf[4:]) == 0 {
				delete(maps, port)
			} else {
				maps[port] = true
			}
			binary.BigEndian.PutUint16(resp[42:], port+uint16(offset))
			mu.Unlock()
			copy(resp[44:60], net.ParseIP("203.0.113.9").To16())
			pc.WriteTo(resp, from)
		}
	}()
	p := &pcpMapper{gw: pc.LocalAddr().String(), local: net.ParseIP("127.0.0.1")}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if ip, err := p.externalIP(ctx); err != nil || ip != "203.0.113.9" {
		t.Fatalf("outside address %q, %v", ip, err)
	}
	if err := p.add(ctx, "tcp", 7300, time.Hour); err != nil || !mapped(7300) {
		t.Fatalf("map: %v %v", err, maps)
	}
	if err := p.remove(ctx, "tcp", 7300); err != nil || mapped(7300) {
		t.Fatalf("remove: %v %v", err, maps)
	}
	mu.Lock()
	offset = 5
	mu.Unlock()
	if err := p.add(ctx, "udp", 7301, time.Hour); err == nil {
		t.Fatal("another port outside was taken as fine")
	}
}
