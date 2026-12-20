package main

// Lines already tested (DESIGN.md 16.50). The line test (upfront.go) takes
// about two seconds before a watcher's first picture, and fills the line
// while it runs. Between the same two internet connections it gives the same
// answer time after time, so the answer is kept in a small file beside the
// app's settings and used at once the next time. A new pair of connections
// (someone new, another network, a VPN switched on) is tested as before, and
// so is one whose last stream lost too much.
//
// The file holds no addresses: each pair is a hash of both.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	lineGood   = 30 * 24 * time.Hour // a line not used for this long is tested again
	lineForget = 3.0                 // a stream losing more than this, % on average: so is its line
	linesMost  = 200
)

var linesF = flag.String("lines", "", "a file to remember tested lines in (none: each is tested every time)")

type lineSeen struct {
	Kbps   float64 `json:"kbps"`
	Tested int64   `json:"tested"` // when, Unix seconds
	Used   int64   `json:"used"`   // the last stream that did well on it
}

type lineBook struct {
	mu sync.Mutex
	m  map[string]lineSeen
}

var lines lineBook

func (b *lineBook) load() {
	if b.m != nil {
		return
	}
	b.m = map[string]lineSeen{}
	if j, err := os.ReadFile(*linesF); err == nil {
		_ = json.Unmarshal(j, &b.m) // (a damaged one: everything is tested again)
	}
}

func (b *lineBook) save() {
	if len(b.m) > linesMost {
		keys := make([]string, 0, len(b.m))
		for k := range b.m {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return b.m[keys[i]].Used > b.m[keys[j]].Used })
		for _, k := range keys[linesMost:] {
			delete(b.m, k)
		}
	}
	j, _ := json.Marshal(b.m)
	if os.WriteFile(*linesF+".new", j, 0o600) == nil {
		_ = os.Rename(*linesF+".new", *linesF)
	}
}

func (b *lineBook) get(key string) (bool, lineSeen) {
	if *linesF == "" || key == "" {
		return false, lineSeen{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	l, ok := b.m[key]
	return ok && l.Kbps > 0 && time.Since(time.Unix(l.Used, 0)) < lineGood, l
}

// change edits the book and saves it.
func (b *lineBook) change(key string, f func()) {
	if *linesF == "" || key == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	f()
	b.save()
}

func (b *lineBook) put(key string, kbps float64) {
	now := time.Now().Unix()
	b.change(key, func() { b.m[key] = lineSeen{Kbps: kbps, Tested: now, Used: now} })
}

// keep: a stream did well on it.
func (b *lineBook) keep(key string) {
	b.change(key, func() {
		if l, ok := b.m[key]; ok {
			l.Used = time.Now().Unix()
			b.m[key] = l
		}
	})
}

func (b *lineBook) forget(key string) { b.change(key, func() { delete(b.m, key) }) }

// lineKey names the two internet connections a watcher's goes between ("":
// unknown): this side's address as the outside sees it, and theirs.
func lineKey(pc *webrtc.PeerConnection) string {
	sctp := pc.SCTP()
	if sctp == nil || sctp.Transport() == nil || sctp.Transport().ICETransport() == nil {
		return ""
	}
	pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return ""
	}
	ours := pair.Local.Address
	if d := pc.LocalDescription(); d != nil && pair.Local.Typ != webrtc.ICECandidateTypeSrflx {
		ours = outsideAddr(d.SDP, ours)
	}
	return lineName(ours, pair.Remote.Address)
}

// outsideAddr: the address a server said we have, among the candidates in
// an offer or answer; else the one given.
func outsideAddr(sdp, other string) string {
	for _, l := range strings.Split(sdp, "\n") {
		f := strings.Fields(l)
		if len(f) > 7 && strings.HasPrefix(f[0], "a=candidate:") && f[6] == "typ" && f[7] == "srflx" {
			return f[4]
		}
	}
	return other
}

func lineName(ours, theirs string) string {
	h := sha256.Sum256([]byte(home(ours) + " " + home(theirs)))
	return base64.RawURLEncoding.EncodeToString(h[:12])
}

// home: what of an address stays the same for a connection (IPv6 ones change
// their second half every day).
func home(a string) string {
	if ip := net.ParseIP(a); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return a
}
