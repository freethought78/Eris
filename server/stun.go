package main

// The server's own STUN answer (DESIGN.md 15.5): on UDP, at the same port
// number as its TCP one, it tells whoever asks the internet address and
// port it saw them come from. Players and hosts on the direct road ask it,
// so their routers open a way through for each other (hole punching), with
// no outside STUN server involved. Only Binding requests (RFC 5389) are
// answered; the answer is about as small as the question.

import (
	"encoding/binary"
	"log"
	"net"
)

const stunCookie = 0x2112A442

// stunServe answers on UDP port until the server stops. With intro, the
// same port also introduces friends to servers at home (link.go): its
// packets never look like STUN's.
func stunServe(port int, intro *introducer) {
	c, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		log.Printf("stun: UDP %d: %v (the direct road for Play Together needs forwarded ports instead)", port, err)
		return
	}
	go stunAnswers(c, intro)
}

func stunAnswers(c *net.UDPConn, intro *introducer) {
	buf := make([]byte, 1500)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if resp := stunAnswer(buf[:n], from); resp != nil {
			_, _ = c.WriteToUDP(resp, from)
		} else if intro != nil {
			intro.packet(c, buf[:n], from)
		}
	}
}

// stunAnswer is the Binding success response to a Binding request from
// `from`, with its address in XOR-MAPPED-ADDRESS; nil for anything else.
func stunAnswer(b []byte, from *net.UDPAddr) []byte {
	be := binary.BigEndian
	if len(b) < 20 || be.Uint16(b[0:]) != 0x0001 || be.Uint32(b[4:]) != stunCookie || int(be.Uint16(b[2:]))+20 != len(b) {
		return nil
	}
	var attr []byte
	port := uint16(from.Port) ^ uint16(stunCookie>>16)
	if ip := from.IP.To4(); ip != nil {
		attr = make([]byte, 12)
		be.PutUint16(attr[0:], 0x0020)
		be.PutUint16(attr[2:], 8)
		attr[5] = 0x01
		be.PutUint16(attr[6:], port)
		be.PutUint32(attr[8:], be.Uint32(ip)^stunCookie)
	} else if ip := from.IP.To16(); ip != nil {
		attr = make([]byte, 24)
		be.PutUint16(attr[0:], 0x0020)
		be.PutUint16(attr[2:], 20)
		attr[5] = 0x02
		be.PutUint16(attr[6:], port)
		key := append(append([]byte{}, b[4:8]...), b[8:20]...) // the cookie, then the transaction ID
		for i := 0; i < 16; i++ {
			attr[8+i] = ip[i] ^ key[i]
		}
	} else {
		return nil
	}
	resp := make([]byte, 20, 20+len(attr))
	be.PutUint16(resp[0:], 0x0101)
	be.PutUint16(resp[2:], uint16(len(attr)))
	copy(resp[4:20], b[4:20]) // the cookie and transaction ID
	return append(resp, attr...)
}
