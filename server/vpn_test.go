package main

import "testing"

func TestVPNNames(t *testing.T) {
	for _, n := range []string{"wg-mullvad", "Mullvad", "NordLynx", "tun0", "ProtonVPN", "OpenVPN TAP-Windows6", "utun3", "ppp0"} {
		if !vpnName.MatchString(n) {
			t.Errorf("%q not seen as a VPN", n)
		}
	}
	for _, n := range []string{"enp3s0", "wlo1", "Wi-Fi", "Ethernet", "Ethernet 2", "eth0", "en0", "docker0"} {
		if vpnName.MatchString(n) {
			t.Errorf("%q seen as a VPN", n)
		}
	}
	if g := vpnGuess(); g != "" {
		t.Logf("this PC's way out looks like a VPN: %s", g)
	}
}
