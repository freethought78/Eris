package main

// PCP (Port Control Protocol, RFC 6887): NAT-PMP's successor, spoken by
// newer routers and by some providers' shared-address equipment, which
// UPnP never reaches. Same port as NAT-PMP (5351 on the router). We ask it
// to map the server's ports to the same ports outside; a router that can
// only give other ports outside is reported, not used (the join link
// names one port). DESIGN.md 16.23.

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const pcpPort = 5351

type pcpMapper struct {
	gw     string // the router's address (host:port)
	local  net.IP // this PC's address towards it
	nonces map[string][12]byte
}

func (p *pcpMapper) kind() string { return "PCP" }

var pcpResults = map[byte]string{
	1: "the router doesn't speak this PCP version", 2: "not allowed", 3: "the router didn't understand the request",
	4: "unsupported request", 5: "unsupported option", 6: "malformed option", 7: "the router's network failed",
	8: "the router has no room for more mappings", 9: "unsupported protocol", 10: "the user has too many mappings",
	11: "the router can't give that address", 12: "the address is already mapped", 13: "a nonce mismatch",
}

// mapPort asks for proto/port (lifetime 0 removes it) and gives the
// address and port the router assigned outside.
func (p *pcpMapper) mapPort(ctx context.Context, proto string, port int, lease time.Duration) (net.IP, int, error) {
	if p.nonces == nil {
		p.nonces = map[string][12]byte{}
	}
	key := fmt.Sprintf("%s/%d", proto, port)
	nonce, ok := p.nonces[key]
	if !ok {
		rand.Read(nonce[:])
		p.nonces[key] = nonce // the same nonce renews and removes the same mapping
	}
	req := make([]byte, 60)
	req[0], req[1] = 2, 1 // version 2, MAP
	binary.BigEndian.PutUint32(req[4:], uint32(lease.Seconds()))
	copy(req[8:24], p.local.To16())
	copy(req[24:36], nonce[:])
	req[36] = map[string]byte{"tcp": 6, "udp": 17}[strings.ToLower(proto)]
	binary.BigEndian.PutUint16(req[40:], uint16(port))
	binary.BigEndian.PutUint16(req[42:], uint16(port)) // the same port outside, please
	if p.local.To4() != nil {
		copy(req[44:60], net.IPv4zero.To16()) // any outside address (IPv4)
	}
	c, err := net.Dial("udp", p.gw)
	if err != nil {
		return nil, 0, err
	}
	defer c.Close()
	// RFC 6887 8.1.1: resend with growing waits until an answer comes.
	wait := 250 * time.Millisecond
	buf := make([]byte, 1100)
	for {
		if _, err := c.Write(req); err != nil {
			return nil, 0, err
		}
		deadline := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		c.SetReadDeadline(deadline)
		n, err := c.Read(buf)
		if err == nil && n >= 60 && buf[0] == 2 && buf[1] == 0x81 && [12]byte(buf[24:36]) == nonce {
			if buf[3] != 0 {
				why := pcpResults[buf[3]]
				if why == "" {
					why = fmt.Sprintf("result %d", buf[3])
				}
				return nil, 0, errors.New(why)
			}
			return net.IP(append([]byte(nil), buf[44:60]...)), int(binary.BigEndian.Uint16(buf[42:])), nil
		}
		if ctx.Err() != nil {
			return nil, 0, errors.New("no PCP answer from the router")
		}
		if wait < 2*time.Second {
			wait *= 2
		}
	}
}

func (p *pcpMapper) externalIP(ctx context.Context) (string, error) {
	ip, _, err := p.mapPort(ctx, "tcp", 9, 2*time.Minute) // a short look (port 9: nothing listens)
	if err != nil {
		return "", err
	}
	p.mapPort(ctx, "tcp", 9, 0)
	if v4 := ip.To4(); v4 != nil {
		return v4.String(), nil
	}
	return ip.String(), nil
}

func (p *pcpMapper) add(ctx context.Context, proto string, port int, lease time.Duration) error {
	_, got, err := p.mapPort(ctx, proto, port, lease)
	if err == nil && got != port {
		p.mapPort(ctx, proto, port, 0)
		return fmt.Errorf("the router offered port %d outside instead", got)
	}
	return err
}

func (p *pcpMapper) remove(ctx context.Context, proto string, port int) error {
	_, _, err := p.mapPort(ctx, proto, port, 0)
	return err
}
