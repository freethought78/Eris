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
	if r.ip != "203.0.113.7" || len(st["ports"].([]string)) != 2 || st["error"] != "" || !f.mapped["tcp"] || !f.mapped["udp"] {
		t.Fatalf("status %v, mapped %v", st, f.mapped)
	}
	r.close()
	if f.removed != 2 || len(f.mapped) != 0 {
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
