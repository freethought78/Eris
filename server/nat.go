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

// findRouter looks for a router that forwards ports: UPnP first, then NAT-PMP.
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
		p := &pmpMapper{natpmp.NewClientWithTimeout(gw, 2*time.Second)}
		if _, err := p.externalIP(ctx); err == nil {
			return p, nil
		}
	}
	return nil, errors.New("no router here forwards ports on request (UPnP and NAT-PMP are off, or not offered)")
}

// router keeps the server's ports forwarded.
type router struct {
	mu     sync.Mutex
	m      portMapper
	ip     string   // the internet address the router has
	ports  []string // "TCP 7300", "UDP 7301": forwarded now
	err    string   // why not, if not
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
	r.asking = append(r.asking, struct {
		proto string
		port  int
	}{"tcp", tcpPort}, struct {
		proto string
		port  int
	}{"udp", udpPort}, struct {
		proto string
		port  int
	}{"udp", tcpPort}) // STUN, for Play Together's direct road (stun.go)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	m, err := find(ctx)
	if err != nil {
		r.err = err.Error()
		log.Printf("router: %v; friends need the ports forwarded by hand (TCP %d, UDP %d and %d)", err, tcpPort, udpPort, tcpPort)
		return r
	}
	r.m = m
	if ip, err := m.externalIP(ctx); err == nil && net.ParseIP(ip) != nil && !net.ParseIP(ip).IsPrivate() && !net.ParseIP(ip).IsUnspecified() {
		r.ip = ip
	} else if err == nil && ip != "" {
		r.err = fmt.Sprintf("the router's own internet address is %s, a private one: another router or the provider sits in front of it, so friends may still not get in", ip)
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
				r.renew(ctx)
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

// close takes the forwards down (the server is stopping).
func (r *router) close() {
	if r == nil || r.m == nil {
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
	return map[string]any{"on": true, "kind": kind, "ip": r.ip, "ports": r.ports, "error": r.err}
}
