// Package portmap asks the home router to forward one UDP port to this PC
// (UPnP, or NAT-PMP), as the server does for its own (server/nat.go, where
// this comes from), and says the internet address the router has. The host
// helper uses it for the direct road to players (cmd/ptsend/direct.go):
// players reach it straight, with nothing relayed and no outside server.
package portmap

import (
	"context"
	"errors"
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
	err := u.c.AddPortMappingCtx(ctx, "", uint16(port), strings.ToUpper(proto), uint16(port), u.local, true, "Eris stream", uint32(lease.Seconds()))
	if err != nil && lease > 0 {
		// Some routers only take permanent forwards (lease 0).
		err = u.c.AddPortMappingCtx(ctx, "", uint16(port), strings.ToUpper(proto), uint16(port), u.local, true, "Eris stream", 0)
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

// Forward is one forwarded port, kept up until Close.
type Forward struct {
	IP   string // the router's internet address
	Kind string // "UPnP" or "NAT-PMP"
	m    portMapper
	port int
	stop chan struct{}
	once sync.Once
}

const (
	lease = time.Hour
	renew = 20 * time.Minute
)

// UDP asks the router to forward a UDP port here (waiting up to timeout),
// and keeps it forwarded until Close.
func UDP(port int, timeout time.Duration) (*Forward, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	m, err := findRouter(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.add(ctx, "UDP", port, lease); err != nil {
		return nil, err
	}
	ip, err := m.externalIP(ctx)
	if err != nil || net.ParseIP(ip) == nil {
		return nil, errors.New("the router didn't say its internet address")
	}
	f := &Forward{IP: ip, Kind: m.kind(), m: m, port: port, stop: make(chan struct{})}
	go func() {
		t := time.NewTicker(renew)
		defer t.Stop()
		for {
			select {
			case <-f.stop:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				_ = m.add(ctx, "UDP", port, lease)
				cancel()
			}
		}
	}()
	return f, nil
}

// Close takes the forward down.
func (f *Forward) Close() {
	f.once.Do(func() {
		close(f.stop)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = f.m.remove(ctx, "UDP", f.port)
	})
}
