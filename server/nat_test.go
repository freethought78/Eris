package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeRouter struct {
	mu      sync.Mutex
	ip      string
	refuse  string // a protocol it refuses
	mapped  map[string]bool
	removed int
}

func (f *fakeRouter) kind() string { return "fake" }
func (f *fakeRouter) externalIP(context.Context) (string, error) {
	return f.ip, nil
}
func (f *fakeRouter) add(_ context.Context, proto string, port int, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if proto == f.refuse {
		return errors.New("ConflictInMappingEntry")
	}
	f.mapped[proto] = true
	return nil
}
func (f *fakeRouter) remove(_ context.Context, proto string, port int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.mapped, proto)
	f.removed++
	return nil
}

func TestRouterForwards(t *testing.T) {
	f := &fakeRouter{ip: "203.0.113.7", mapped: map[string]bool{}}
	r := openPorts(func(context.Context) (portMapper, error) { return f, nil }, 7300, 7301)
	st := r.status()
	if r.ip != "203.0.113.7" || len(st["ports"].([]string)) != 3 || st["error"] != "" || !f.mapped["tcp"] || !f.mapped["udp"] {
		t.Fatalf("status %v, mapped %v", st, f.mapped)
	}
	r.close()
	if f.removed != 3 || len(f.mapped) != 0 {
		t.Fatalf("forwards left after stopping: %v", f.mapped)
	}
	r.close() // twice is harmless

	// A router behind another one, refusing UDP: said, not hidden.
	g := &fakeRouter{ip: "192.168.1.1", refuse: "udp", mapped: map[string]bool{}}
	r = openPorts(func(context.Context) (portMapper, error) { return g, nil }, 7300, 7301)
	if r.ip != "" || r.status()["error"] == "" {
		t.Fatalf("a private address or a refusal wasn't reported: %v", r.status())
	}
	r.close()

	// No router that forwards: the server goes on, saying why.
	r = openPorts(func(context.Context) (portMapper, error) { return nil, errors.New("none") }, 7300, 7301)
	if r.status()["error"] != "none" || r.ip != "" {
		t.Fatalf("%v", r.status())
	}
	r.close()
	var nilRouter *router
	nilRouter.close()
	if nilRouter.status()["on"] != false {
		t.Fatal("a server without router forwarding says it's on")
	}
}

// A provider's shared address (100.64.0.0/10) is never taken for a public
// one (it used to go in the join link), nor a home network's.
func TestAddrKind(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7": "public", "100.64.1.2": "shared", "100.127.255.1": "shared", "100.128.0.1": "public",
		"192.168.1.1": "private", "10.0.0.1": "private", "172.16.4.4": "private", "0.0.0.0": "", "": "",
		"2001:db8::1": "public", "fd00::1": "private",
	} {
		if got := addrKind(ip); got != want {
			t.Errorf("%s: %q, want %q", ip, got, want)
		}
	}
}

type fakeHoles struct {
	mu     sync.Mutex
	open_  map[uint16]string
	next   uint16
	refuse bool
}

func (f *fakeHoles) open(_ context.Context, ip, proto string, port int, _ time.Duration) (uint16, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse {
		return 0, errors.New("not allowed")
	}
	f.next++
	f.open_[f.next] = ip
	return f.next, nil
}
func (f *fakeHoles) renew(_ context.Context, id uint16, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.open_[id]; !ok {
		return errors.New("no such pinhole")
	}
	return nil
}
func (f *fakeHoles) shut(_ context.Context, id uint16) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.open_, id)
	return nil
}

// IPv6: behind a provider's shared IPv4 address, the router's IPv6 firewall
// is opened for this PC's address (every port), kept open, and shut when
// the server stops; a router that refuses is reported.
func TestIPv6Pinholes(t *testing.T) {
	f := &fakeRouter{ip: "100.70.1.2", mapped: map[string]bool{}}
	r := openPorts(func(context.Context) (portMapper, error) { return f, nil }, 7300, 7301)
	if r.ip != "" || r.status()["behind"] != "provider" {
		t.Fatalf("a shared address went unnoticed: %v", r.status())
	}
	h := &fakeHoles{open_: map[uint16]string{}}
	r.openIPv6(func(context.Context) (pinholer, error) { return h, nil }, "2001:db8::5")
	if !r.open6() || len(h.open_) != 3 {
		t.Fatalf("pinholes: %v %v", r.status(), h.open_)
	}
	r.renew6(context.Background())
	if len(h.open_) != 3 {
		t.Fatalf("renewing opened more: %v", h.open_)
	}
	r.close()
	if len(h.open_) != 0 {
		t.Fatalf("pinholes left after stopping: %v", h.open_)
	}
	g := &fakeHoles{open_: map[uint16]string{}, refuse: true}
	r = openPorts(func(context.Context) (portMapper, error) { return nil, errors.New("none") }, 7300, 7301)
	r.openIPv6(func(context.Context) (pinholer, error) { return g, nil }, "2001:db8::5")
	if r.open6() || r.status()["error6"] == "" {
		t.Fatalf("a refusal wasn't reported: %v", r.status())
	}
	r.close()
}
