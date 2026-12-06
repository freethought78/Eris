package main

// IPv6 for hosting (DESIGN.md 16.23). Many providers that share one IPv4
// address among many homes (where no router setting can let friends in)
// give every home real IPv6 addresses, which need no port forwarding at
// all: only the router's firewall has to let the server's ports through.
// The server finds this PC's lasting IPv6 address and asks the router (UPnP
// IGDv2's IPv6 firewall control) to open a "pinhole" for its ports; the
// join link uses it when there's no IPv4 address friends can reach. It
// works for friends who have IPv6 too (roughly half of home connections).

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
)

// ula: unique local IPv6 addresses (fc00::/7), the home network's own.
var ula = &net.IPNet{IP: net.ParseIP("fc00::"), Mask: net.CIDRMask(7, 128)}

func usableIPv6(ip net.IP) bool {
	return ip != nil && ip.To4() == nil && ip.IsGlobalUnicast() && !ula.Contains(ip)
}

// stableIPv6 is this PC's lasting global IPv6 address, or "". Temporary
// (privacy) addresses change every day or so, so they're passed over where
// the system says which they are (Linux).
func stableIPv6() string {
	if runtime.GOOS == "linux" {
		if f, err := os.Open("/proc/net/if_inet6"); err == nil {
			defer f.Close()
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				// address, interface index, prefix length, scope, flags, name
				fs := strings.Fields(sc.Text())
				if len(fs) < 6 || fs[3] != "00" {
					continue
				}
				var flags uint32
				fmt.Sscanf(fs[4], "%x", &flags)
				if flags&0x01 != 0 || flags&0x20 != 0 { // temporary, deprecated
					continue
				}
				b, err := hex.DecodeString(fs[0])
				if err != nil || len(b) != 16 {
					continue
				}
				if ip := net.IP(b); usableIPv6(ip) {
					return ip.String()
				}
			}
			return ""
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && usableIPv6(n.IP) {
			return n.IP.String()
		}
	}
	return ""
}

// pinholer opens the router's IPv6 firewall for one address's ports.
type pinholer interface {
	open(ctx context.Context, ip, proto string, port int, lease time.Duration) (uint16, error)
	renew(ctx context.Context, id uint16, lease time.Duration) error
	shut(ctx context.Context, id uint16) error
}

type upnpPinholes struct {
	c *internetgateway2.WANIPv6FirewallControl1
}

func (u upnpPinholes) open(ctx context.Context, ip, proto string, port int, lease time.Duration) (uint16, error) {
	n := map[string]uint16{"tcp": 6, "udp": 17}[proto]
	return u.c.AddPinholeCtx(ctx, "", 0, ip, uint16(port), n, uint32(lease.Seconds()))
}
func (u upnpPinholes) renew(ctx context.Context, id uint16, lease time.Duration) error {
	return u.c.UpdatePinholeCtx(ctx, id, uint32(lease.Seconds()))
}
func (u upnpPinholes) shut(ctx context.Context, id uint16) error {
	return u.c.DeletePinholeCtx(ctx, id)
}

// findPinholer: the router's IPv6 firewall control, if it offers one that
// takes requests.
func findPinholer(ctx context.Context) (pinholer, error) {
	cs, _, err := internetgateway2.NewWANIPv6FirewallControl1ClientsCtx(ctx)
	if err != nil || len(cs) == 0 {
		return nil, fmt.Errorf("the router doesn't offer IPv6 firewall control")
	}
	for _, c := range cs {
		if on, allowed, err := c.GetFirewallStatusCtx(ctx); err == nil && (!on || allowed) {
			return upnpPinholes{c}, nil
		}
	}
	return nil, fmt.Errorf("the router's IPv6 firewall doesn't take requests")
}
