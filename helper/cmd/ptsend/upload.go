package main

// What this PC's upload was seen to take, kept in a small file beside the
// app's settings, so that taking someone on is at once from the second time
// on (DESIGN.md 16.27), as tested lines are for streaming (16.50). By
// internet connection, as a hash of its address: another network is learnt
// afresh. Wrong for once (the line is busier today)? Then what's passed on
// begins to wait, the last who came goes to someone else, and the lower
// figure is kept.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const upGood = 30 * 24 * time.Hour

type seen struct {
	Kbps float64 `json:"kbps"`
	At   int64   `json:"at"`
}

type upload struct {
	file string
	mu   sync.Mutex
	key  string // the connection we're on
}

func (u *upload) read() map[string]seen {
	m := map[string]seen{}
	if j, err := os.ReadFile(u.file); err == nil {
		_ = json.Unmarshal(j, &m) // (a damaged one: learnt again)
	}
	return m
}

// get: what the connection with this outside address took (0: unknown).
func (u *upload) get(addr string) float64 {
	if u.file == "" || addr == "" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	h := sha256.Sum256([]byte("up " + addr))
	u.key = base64.RawURLEncoding.EncodeToString(h[:12])
	s := u.read()[u.key]
	if time.Since(time.Unix(s.At, 0)) > upGood {
		return 0
	}
	return s.Kbps
}

func (u *upload) put(kbps float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.file == "" || u.key == "" {
		return
	}
	m := u.read()
	for k, s := range m {
		if time.Since(time.Unix(s.At, 0)) > upGood {
			delete(m, k)
		}
	}
	m[u.key] = seen{Kbps: kbps, At: time.Now().Unix()}
	j, _ := json.Marshal(m)
	if os.WriteFile(u.file+".new", j, 0o600) == nil {
		_ = os.Rename(u.file+".new", u.file)
	}
}

// outside: this PC's address in an answer of ours, as the outside sees it,
// or the first there is. An IPv6 one by its network: the rest of it changes
// every day.
func outside(sdp string) string {
	first := ""
	for _, l := range strings.Split(sdp, "\n") {
		f := strings.Fields(l)
		if len(f) < 8 || !strings.HasPrefix(f[0], "a=candidate:") || f[6] != "typ" {
			continue
		}
		a := f[4]
		if ip := net.ParseIP(a); ip != nil && ip.To4() == nil {
			a = ip.Mask(net.CIDRMask(64, 128)).String()
		}
		if f[7] == "srflx" {
			return a
		}
		if first == "" {
			first = a
		}
	}
	return first
}
