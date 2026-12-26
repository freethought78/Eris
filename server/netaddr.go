package main

import (
	"net"
)

// outboundIP: the address this PC reaches the internet from (towards public,
// if given), or "" with no route. Nothing is sent: only the route is asked
// for. For the router checks (nat.go, DESIGN.md 16.23).
func outboundIP(public string) string {
	target := public
	if target == "" {
		target = "192.0.2.1" // any internet address
	}
	c, err := net.Dial("udp4", net.JoinHostPort(target, "9"))
	if err != nil {
		return ""
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || a.IP.IsLoopback() || a.IP.IsUnspecified() {
		return ""
	}
	return a.IP.String()
}
