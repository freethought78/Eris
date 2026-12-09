package main

// Asking the router to forward the server's ports (Dev Notes #99), so a
// host doesn't have to set up port forwarding: UPnP (most home routers),
// or NAT-PMP (Apple's and some others). The router also says the internet
// address, which goes in the join link (Dev Notes #93) and is what voice
// offers callers. Nothing is relayed: friends still connect straight to
// this PC. The forwards last an hour and are renewed every 20 minutes, and
// are taken down when the server stops. Routers with UPnP turned off, and
// connections that share one internet address among many homes (some
// mobile and satellite providers), still need forwarding by hand.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/jackpal/gateway"
	natpmp "github.com/jackpal/go-nat-pmp"
)

// portMapper is a router that forwards ports on request.
type portMapper interface {
	kind() string
	externalIP(ctx context.Context) (string, error)
	add(ctx context.Context, proto string, port int, lease time.Duration) error
	remove(ctx context.Context, proto string, port int) error
}

// igd is what the three UPnP gateway services have in common.
type igd interface {
	AddPortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string, NewInternalPort uint16,
		NewInternalClient string, NewEnabled bool, NewPortMappingDescription string, NewLeaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string) error
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
	GetServiceClient() *goupnp.ServiceClient
}

type upnpMapper struct {
	c     igd
	local string // this PC's address as the router sees it
}

func (u *upnpMapper) kind() string { return "UPnP" }
func (u *upnpMapper) externalIP(ctx context.Context) (string, error) {
	return u.c.GetExternalIPAddressCtx(ctx)
}
func (u *upnpMapper) add(ctx context.Context, proto string, port int, lease time.Duration) error {
	err := u.c.AddPortMappingCtx(ctx, "", uint16(port), strings.ToUpper(proto), uint16(port), u.local, true, "Eris server", uint32(lease.Seconds()))
	if err != nil && lease > 0 {
		// Some routers only take permanent forwards (lease 0).
		err = u.c.AddPortMappingCtx(ctx, "", uint16(port), strings.ToUpper(proto), uint16(port), u.local, true, "Eris server", 0)
	}
	return err
}
func (u *upnpMapper) remove(ctx context.Context, proto string, port int) error {
	return u.c.DeletePortMappingCtx(ctx, "", uint16(port), strings.ToUpper(proto))
}

type pmpMapper struct{ c *natpmp.Client }

func (p *pmpMapper) kind() string { return "NAT-PMP" }
func (p *pmpMapper) externalIP(context.Context) (string, error) {
	r, err := p.c.GetExternalAddress()
	if err != nil {
		return "", err
	}
	return net.IP(r.ExternalIPAddress[:]).String(), nil
}
func (p *pmpMapper) add(_ context.Context, proto string, port int, lease time.Duration) error {
	_, err := p.c.AddPortMapping(strings.ToLower(proto), port, port, int(lease.Seconds()))
	return err
}
func (p *pmpMapper) remove(_ context.Context, proto string, port int) error {
	_, err := p.c.AddPortMapping(strings.ToLower(proto), port, 0, 0) // a zero lifetime removes it
	return err
}

// localTo is this PC's address on the way to host (the router).
func localTo(host string) string {
	c, err := net.Dial("udp", net.JoinHostPort(host, "9"))
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

// findRouter looks for a router that forwards ports: UPnP first, then PCP,
// then NAT-PMP.
func findRouter(ctx context.Context) (portMapper, error) {
	var found []igd
	if cs, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil {
		for _, c := range cs {
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		if cs, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil {
			for _, c := range cs {
				found = append(found, c)
			}
		}
	}
	if len(found) == 0 {
		if cs, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil {
			for _, c := range cs {
				found = append(found, c)
			}
		}
	}
	for _, c := range found {
		loc := c.GetServiceClient().Location
		host := ""
		if loc != nil {
			host = loc.Hostname()
		} else if u, err := url.Parse(c.GetServiceClient().RootDevice.URLBaseStr); err == nil {
			host = u.Hostname()
		}
		if local := localTo(host); local != "" {
			return &upnpMapper{c: c, local: local}, nil
		}
	}
	if gw, err := gateway.DiscoverGateway(); err == nil {
		// PCP (pcp.go), then the older NAT-PMP on the same port.
		if local := localTo(gw.String()); local != "" {
			p := &pcpMapper{gw: net.JoinHostPort(gw.String(), strconv.Itoa(pcpPort)), local: net.ParseIP(local)}
			pctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			_, err := p.externalIP(pctx)
			cancel()
			if err == nil {
				return p, nil
			}
		}
		p := &pmpMapper{natpmp.NewClientWithTimeout(gw, 2*time.Second)}
		if _, err := p.externalIP(ctx); err == nil {
			return p, nil
		}
	}
	return nil, errors.New("no router here forwards ports on request (UPnP, PCP and NAT-PMP are off, or not offered)")
}

// router keeps the server's ports forwarded.
type router struct {
	mu     sync.Mutex
	m      portMapper
	ip     string   // the internet address the router has
	ports  []string // "TCP 7300", "UDP 7301": forwarded now
	err    string   // why not, if not
	behind string   // "router" (another router in front) or "provider" (a shared address), if so
	// IPv6 (ipv6.go): this PC's address, and the router's firewall opened for it.
	ip6    string
	ph     pinholer
	holes  map[string]uint16 // "TCP 7300" -> the router's pinhole id
	err6   string
	stop   chan struct{}
	asking []struct {
		proto string
		port  int
	}
}

const (
	routerLease = time.Hour
	routerRenew = 20 * time.Minute
)

// openPorts asks the router (waiting up to a few seconds) and keeps the
// forwards renewed in the background.
func openPorts(find func(context.Context) (portMapper, error), tcpPort, udpPort int) *router {
	r := &router{stop: make(chan struct{})}
	type ask = struct {
		proto string
		port  int
	}
	r.asking = append(r.asking, ask{"tcp", tcpPort})
	if udpPort > 0 { // (no longer asked for by the server: nothing listens there now)
		r.asking = append(r.asking, ask{"udp", udpPort})
	}
	r.asking = append(r.asking, ask{"udp", tcpPort}) // STUN, for the direct road (stun.go)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	m, err := find(ctx)
	if err != nil {
		r.err = err.Error()
		log.Printf("router: %v; friends need the ports forwarded by hand (TCP %d, UDP %d and %d)", err, tcpPort, udpPort, tcpPort)
		return r
	}
	r.m = m
	if ip, err := m.externalIP(ctx); err == nil {
		switch addrKind(ip) {
		case "public":
			r.ip = ip
		case "shared":
			r.behind = "provider"
			r.err = fmt.Sprintf("the router's internet address is %s, one your provider shares among many homes: opening ports on your router can't let friends in from the internet (IPv6 may: see below)", ip)
		case "private":
			r.behind = "router"
			r.err = fmt.Sprintf("the router's own internet address is %s, a home-network one: a second router (often the provider's box) sits in front of it. Turn on UPnP there too, or put that box in bridge mode", ip)
		}
	}
	r.renew(ctx)
	go func() {
		t := time.NewTicker(routerRenew)
		defer t.Stop()
		for {
			select {
			case <-r.stop:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				if r.m != nil {
					r.renew(ctx)
				}
				r.renew6(ctx)
				cancel()
			}
		}
	}()
	return r
}

func (r *router) renew(ctx context.Context) {
	var ok, failed []string
	for _, a := range r.asking {
		name := fmt.Sprintf("%s %d", strings.ToUpper(a.proto), a.port)
		if err := r.m.add(ctx, a.proto, a.port, routerLease); err != nil {
			failed = append(failed, fmt.Sprintf("%s (%v)", name, err))
		} else {
			ok = append(ok, name)
		}
	}
	r.mu.Lock()
	first := r.ports == nil
	r.ports = ok
	if len(failed) > 0 {
		r.err = "the router refused " + strings.Join(failed, ", ")
	}
	r.mu.Unlock()
	if first || len(failed) > 0 {
		log.Printf("router (%s): forwarded %s%s; internet address %s", r.m.kind(), strings.Join(ok, " and "),
			map[bool]string{true: "; refused " + strings.Join(failed, ", "), false: ""}[len(failed) > 0], orNone(r.ip))
	}
}

func orNone(s string) string {
	if s == "" {
		return "not given"
	}
	return s
}

// openIPv6 asks the router's IPv6 firewall to let the server's ports
// through to addr (this PC's lasting IPv6 address), and keeps them open.
func (r *router) openIPv6(find func(context.Context) (pinholer, error), addr string) {
	if addr == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	r.mu.Lock()
	r.ip6 = addr
	r.mu.Unlock()
	ph, err := find(ctx)
	if err != nil {
		r.mu.Lock()
		r.err6 = err.Error()
		r.mu.Unlock()
		log.Printf("router: IPv6 address %s, but %v: friends with IPv6 get in only if the router lets them anyway", addr, err)
		return
	}
	r.mu.Lock()
	r.ph, r.holes = ph, map[string]uint16{}
	r.mu.Unlock()
	r.renew6(ctx)
	if r.m == nil { // no IPv4 forwards to renew alongside: keep these open on their own
		go func() {
			t := time.NewTicker(routerRenew)
			defer t.Stop()
			for {
				select {
				case <-r.stop:
					return
				case <-t.C:
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					r.renew6(ctx)
					cancel()
				}
			}
		}()
	}
}

// renew6 opens (or keeps open) the IPv6 pinholes.
func (r *router) renew6(ctx context.Context) {
	r.mu.Lock()
	ph, addr := r.ph, r.ip6
	r.mu.Unlock()
	if ph == nil {
		return
	}
	var failed []string
	for _, a := range r.asking {
		name := fmt.Sprintf("%s %d", strings.ToUpper(a.proto), a.port)
		r.mu.Lock()
		id, had := r.holes[name]
		r.mu.Unlock()
		var err error
		if had {
			err = ph.renew(ctx, id, routerLease)
		}
		if !had || err != nil {
			id, err = ph.open(ctx, addr, a.proto, a.port, routerLease)
		}
		r.mu.Lock()
		if err != nil {
			delete(r.holes, name)
			failed = append(failed, fmt.Sprintf("%s (%v)", name, err))
		} else {
			r.holes[name] = id
		}
		r.mu.Unlock()
	}
	r.mu.Lock()
	first := r.err6 == "" && len(r.holes) > 0
	r.err6 = ""
	if len(failed) > 0 {
		r.err6 = "the router's IPv6 firewall refused " + strings.Join(failed, ", ")
	}
	r.mu.Unlock()
	if len(failed) > 0 || first {
		log.Printf("router: IPv6 %s: %s", addr, map[bool]string{true: r.err6, false: "the firewall lets the server's ports through"}[len(failed) > 0])
	}
}

// open6: the router's IPv6 firewall lets all the server's ports through.
func (r *router) open6() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ip6 != "" && r.ph != nil && len(r.holes) == len(r.asking)
}

// close takes the forwards down (the server is stopping).
func (r *router) close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	ph, holes := r.ph, r.holes
	r.mu.Unlock()
	if ph != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		for _, id := range holes {
			ph.shut(ctx, id)
		}
		cancel()
		r.mu.Lock()
		r.holes = map[string]uint16{}
		r.mu.Unlock()
	}
	if r.m == nil {
		select {
		case <-r.stop:
		default:
			close(r.stop)
		}
		return
	}
	select {
	case <-r.stop:
		return
	default:
		close(r.stop)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, a := range r.asking {
		r.m.remove(ctx, a.proto, a.port)
	}
}

// status is what the Host panel shows.
func (r *router) status() map[string]any {
	if r == nil {
		return map[string]any{"on": false}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	kind := ""
	if r.m != nil {
		kind = r.m.kind()
	}
	holes := []string{}
	for name := range r.holes {
		holes = append(holes, name)
	}
	need := []string{}
	for _, a := range r.asking {
		need = append(need, fmt.Sprintf("%s %d", strings.ToUpper(a.proto), a.port))
	}
	return map[string]any{"on": true, "kind": kind, "ip": r.ip, "ports": r.ports, "error": r.err, "behind": r.behind,
		"ip6": r.ip6, "open6": holes, "error6": r.err6, "need": need, "lan": outboundIP("")}
}

// sharedNet: addresses providers share among many homes (carrier-grade NAT,
// RFC 6598). They look public to Go's IsPrivate, but nobody outside can
// reach a home through one.
var sharedNet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// addrKind says what kind of internet address a router reports: "public"
// (friends can reach it), "shared" (the provider's, among many homes),
// "private" (a home network's: another router in front), or "" (none).
func addrKind(s string) string {
	ip := net.ParseIP(s)
	switch {
	case ip == nil || ip.IsUnspecified():
		return ""
	case sharedNet.Contains(ip):
		return "shared"
	case ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast():
		return "private"
	case ip.IsGlobalUnicast():
		return "public"
	}
	return ""
}
