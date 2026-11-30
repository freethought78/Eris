package main

// The VPN check for hosts (DESIGN.md 15): a VPN on the host's PC sends the
// server's traffic out through the VPN, so friends outside the home can't
// reach it (hosting with a VPN on isn't supported: turn it off while
// hosting). This guesses whether the PC's way out to the internet is a VPN.

import (
	"net"
	"regexp"
)

var vpnName = regexp.MustCompile(`(?i)(tun|tap|wg|wireguard|mullvad|nord|proton|openvpn|expressvpn|surfshark|windscribe|cyberghost|ipvanish|pia|private internet|hotspot shield|vpn|ppp|utun)`)

// vpnGuess names the VPN the PC's internet traffic goes through ("": none
// seen).
func vpnGuess() string {
	c, err := net.Dial("udp", "1.1.1.1:53") // picks the way out; sends nothing
	if err != nil {
		return ""
	}
	local := c.LocalAddr().(*net.UDPAddr).IP
	c.Close()
	ifs, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, it := range ifs {
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || !n.IP.Equal(local) {
				continue
			}
			if it.Flags&net.FlagPointToPoint != 0 || vpnName.MatchString(it.Name) {
				return it.Name
			}
			return ""
		}
	}
	return ""
}
