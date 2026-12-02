package main

// Too many tries (DESIGN.md 16.11): one address may only try to join, or
// sign in with a token the server doesn't know, so often. That's what
// keeps someone from guessing a server password or member tokens, or
// filling the member list. The address's own PC (loopback: the Host view,
// the browser client's local server, tests) isn't limited.

import (
	"net"
	"sync"
	"time"
)

type tries struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	at     map[string][]time.Time
}

func newTries(n int, window time.Duration) *tries {
	return &tries{n: n, window: window, at: map[string][]time.Time{}}
}

// over says whether ip has used up its tries for now (without counting one).
func (t *tries) over(ip string) bool {
	if a := net.ParseIP(ip); a != nil && a.IsLoopback() {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.recent(ip, time.Now())) >= t.n
}

// note counts a try from ip.
func (t *tries) note(ip string) {
	if a := net.ParseIP(ip); a != nil && a.IsLoopback() {
		return
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.at[ip] = append(t.recent(ip, now), now)
	if len(t.at) > 10000 { // forget the oldest addresses rather than grow forever
		for k, v := range t.at {
			if len(v) == 0 || now.Sub(v[len(v)-1]) >= t.window {
				delete(t.at, k)
			}
		}
	}
}

// recent: ip's tries within the window (called with t.mu held).
func (t *tries) recent(ip string, now time.Time) []time.Time {
	keep := t.at[ip][:0]
	for _, x := range t.at[ip] {
		if now.Sub(x) < t.window {
			keep = append(keep, x)
		}
	}
	t.at[ip] = keep
	return keep
}

var (
	joinTries    = newTries(10, 10*time.Minute) // joining (and wrong passwords)
	badAuthTries = newTries(20, time.Minute)    // signing in with an unknown token
)
