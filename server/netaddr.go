package main

import (
	"net"
	"os"
)

// outboundIP: the address this PC reaches the internet from (towards public,
// if given), or "" with no route. Nothing is sent: only the route is asked
// for.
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

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
