package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/freethought78/eris/helper/internal/portmap"
)

func TestLinesRemembered(t *testing.T) {
	old := *linesF
	*linesF = filepath.Join(t.TempDir(), "lines.json")
	defer func() { *linesF = old; lines = lineBook{} }()
	again := func() { lines = lineBook{} } // the helper starts afresh with each share
	a, b := lineName("203.0.113.5", "198.51.100.7"), lineName("203.0.113.6", "198.51.100.7")
	if a == b {
		t.Fatal("another connection of ours has the same name")
	}
	if ok, _ := lines.get(a); ok {
		t.Fatal("known before any test")
	}
	lines.put(a, 21100)
	again()
	if ok, l := lines.get(a); !ok || l.Kbps != 21100 {
		t.Fatalf("after a restart: %v %+v", ok, l)
	}
	if ok, _ := lines.get(b); ok {
		t.Fatal("the other connection is known too")
	}
	if j, _ := os.ReadFile(*linesF); len(j) == 0 || filepath.Base(*linesF) != "lines.json" || containsAny(string(j), "203.0", "198.51") {
		t.Fatalf("the file: %s", j)
	}
	lines.change(a, func() { l := lines.m[a]; l.Used -= int64((lineGood + time.Hour).Seconds()); lines.m[a] = l })
	if ok, _ := lines.get(a); ok {
		t.Fatal("still known after too long unused")
	}
	lines.keep(a)
	if ok, _ := lines.get(a); !ok {
		t.Fatal("not known after a stream did well on it")
	}
	lines.forget(a)
	again()
	if ok, _ := lines.get(a); ok {
		t.Fatal("known after being forgotten")
	}
	if lineName("2001:db8:1:2:aaaa::1", "x") != lineName("2001:db8:1:2:bbbb::9", "x") || lineName("2001:db8:1:2::1", "x") == lineName("2001:db8:1:3::1", "x") {
		t.Fatal("IPv6: the home half names a connection")
	}
	if got := outsideAddr("a=candidate:1 1 udp 1 192.168.0.3 7402 typ host\r\na=candidate:2 1 udp 1 203.0.113.5 7402 typ srflx raddr 0.0.0.0 rport 0\r\n", "192.168.0.3"); got != "203.0.113.5" {
		t.Fatalf("our outside address: %s", got)
	}
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		for i := 0; i+len(p) <= len(s); i++ {
			if s[i:i+len(p)] == p {
				return true
			}
		}
	}
	return false
}

// Nobody waits for a router that doesn't answer; one that agrees late is
// still used for whoever comes after.
func TestRouterDoesNotHoldViewers(t *testing.T) {
	oldPort, oldRouter := *udpPort, *useRouter
	reset := func() {
		directNet, directAPI, directView, directErr, directFwd, directDone, directOver = nil, nil, nil, nil, nil, false, false
	}
	defer func() { *udpPort, *useRouter, routerUDP = oldPort, oldRouter, portmap.UDP; reset() }()
	*udpPort, *useRouter = 47431, true
	answer := make(chan error)
	routerUDP = func(int, time.Duration) (*portmap.Forward, error) {
		if err := <-answer; err != nil {
			return nil, err
		}
		return &portmap.Forward{IP: "203.0.113.5", Kind: "test"}, nil
	}
	reset()
	t0 := time.Now()
	first, _, err := directSetup() // as the share starts
	if err != nil || first == nil {
		t.Fatal(err)
	}
	if d := time.Since(t0); d > routerWait+300*time.Millisecond {
		t.Fatalf("waited %v", d)
	}
	t0 = time.Now()
	if api, _, _ := directSetup(); api != first || time.Since(t0) > 50*time.Millisecond { // a viewer, the router still silent
		t.Fatalf("a viewer waited %v", time.Since(t0))
	}
	answer <- nil // it agrees after all
	<-routerSaid
	later, _, err := directSetup()
	if err != nil || later == first {
		t.Fatalf("the router's address isn't offered to whoever comes after (%v)", err)
	}
	directFwd = nil // (the test's own: nothing to take down)

	// It says no: nothing changes for anyone.
	*udpPort = 47433
	reset()
	go func() { answer <- errors.New("no router") }()
	if api, _, err := directSetup(); err != nil || api == nil {
		t.Fatal(err)
	}
}
