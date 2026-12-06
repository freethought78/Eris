package main

// The server's daily self-check (DESIGN.md 16.12): once a day (and when the
// owner asks, from the app) the server looks at what keeps it reachable and
// running, and anything wrong goes to the room the owner picked (Dev Notes,
// on the owner's server), posted by the server itself as "Eris server". Each
// problem is posted once when it appears and once when it clears; nothing
// is posted while all is well. Without a room, it goes only to the log.
//
// The checks:
//   - the name in join links (-public) still points at this server;
//   - a free No-IP name is confirmed in time: No-IP deletes one that isn't
//     confirmed every 30 days, by hand (its terms don't allow automating it),
//     and opens the confirmation 7 days before; a reminder is posted every
//     day from day 23 until the owner marks it confirmed in the app;
//   - free disk space, and whether the files limit fits on the disk;
//   - voice (LiveKit) is on;
//   - the last update check didn't fail;
//   - the last backup (a "backup-stamp" file in the data folder, written by
//     tools/vps-setup.sh's nightly backup) is under a day and a half old.

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type checkProblem struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type checkReport struct {
	Ran      int64          `json:"ran"` // unix ms
	Problems []checkProblem `json:"problems"`
	Reminder string         `json:"reminder,omitempty"`
}

type health struct {
	hub    *Hub
	store  *Store
	dir    string
	public string        // the name in join links (-public), or ""
	router func() string // the router's internet address, or ""
	now    func() time.Time

	mu    sync.Mutex
	last  checkReport
	state struct {
		Problems map[string]string `json:"problems"` // what was posted, by key
		Reminded string            `json:"reminded,omitempty"`
	}
}

func newHealth(hub *Hub, store *Store, dir, public string, router func() string) *health {
	h := &health{hub: hub, store: store, dir: dir, public: public, router: router, now: time.Now}
	if b, err := os.ReadFile(filepath.Join(dir, "health.json")); err == nil {
		_ = json.Unmarshal(b, &h.state)
	}
	if h.state.Problems == nil {
		h.state.Problems = map[string]string{}
	}
	return h
}

// every runs the check a couple of minutes after the start (voice is up by
// then), and then once a day.
func (h *health) every(day time.Duration) {
	time.Sleep(2 * time.Minute)
	for {
		h.run()
		time.Sleep(day)
	}
}

// Report is the last check's result (for the app).
func (h *health) Report() checkReport {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last
}

// run checks, posts what changed, and returns the result.
func (h *health) run() checkReport {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	r := checkReport{Ran: now.UnixMilli(), Problems: h.check()}
	r.Reminder = h.reminder(now)
	h.last = r

	var lines []string
	seen := map[string]bool{}
	for _, p := range r.Problems {
		seen[p.Key] = true
		if h.state.Problems[p.Key] != p.Text {
			lines = append(lines, "⚠️ "+p.Text)
			h.state.Problems[p.Key] = p.Text
		}
	}
	var gone []string
	for k := range h.state.Problems {
		if !seen[k] {
			gone = append(gone, k)
		}
	}
	sort.Strings(gone)
	for _, k := range gone {
		lines = append(lines, "✅ Fixed: "+h.state.Problems[k])
		delete(h.state.Problems, k)
	}
	today := now.Format("2006-01-02")
	if r.Reminder != "" && h.state.Reminded != today {
		lines = append(lines, "🔔 "+r.Reminder)
		h.state.Reminded = today
	}
	for _, p := range r.Problems {
		log.Printf("check: %s", p.Text)
	}
	if len(lines) > 0 {
		h.post("Daily check:\n" + strings.Join(lines, "\n"))
	}
	if b, err := json.MarshalIndent(h.state, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(h.dir, "health.json"), b, 0o600)
	}
	return r
}

func (h *health) check() []checkProblem {
	var out []checkProblem
	add := func(key, format string, a ...any) { out = append(out, checkProblem{key, fmt.Sprintf(format, a...)}) }

	// The name in join links still points here.
	if name := h.public; name != "" && net.ParseIP(name) == nil {
		ips, err := net.LookupIP(name)
		switch {
		case err != nil || len(ips) == 0:
			add("name", "%s doesn't lead anywhere any more (%v): nobody can join or reconnect by it. If it's a free No-IP name, it may have expired: confirm or restore it at noip.com.", name, err)
		case !h.ours(ips):
			add("name", "%s points at %s, not at this server (%s): nobody reaches it by that name. Point the name at this server.", name, ips[0], strings.Join(h.ownIPs(), ", "))
		}
	}

	// Disk space, and whether the files limit fits.
	if free, total, err := diskSpace(h.dir); err == nil && total > 0 {
		const gb = 1 << 30
		if free < 2*gb || free*10 < total {
			add("disk", "Only %.1f GB of %.0f GB left on the server's disk.", float64(free)/gb, float64(total)/gb)
		}
		used := h.store.filesSize()
		if limit := h.store.Settings().maxStorage(); uint64(limit) > uint64(used)+free {
			add("files-limit", "The files limit (%d GB) is more than the disk can hold (%.1f GB stored, %.1f GB free): lower it so the oldest files make room before the disk fills.",
				limit>>30, float64(used)/gb, float64(free)/gb)
		}
	}

	// Voice (only when it goes through LiveKit: direct voice needs nothing here).
	if h.hub.lk != nil && h.store.Settings().VoiceLiveKit {
		if on, why := h.hub.lk.enabled(); !on {
			add("voice", "Voice is off: %s.", why)
		}
	}

	// Updates.
	if u := updateNow(); u.State == "error" {
		add("update", "Checking for a newer server failed: %s.", u.Error)
	}

	// The nightly backup.
	if fi, err := os.Stat(filepath.Join(h.dir, "backup-stamp")); err == nil {
		if age := h.now().Sub(fi.ModTime()); age > 36*time.Hour {
			add("backup", "The last backup is %.0f hours old: the nightly backup isn't running.", age.Hours())
		}
	}
	return out
}

// noIPSuffixes: No-IP's free names, which must be confirmed every 30 days.
var noIPSuffixes = []string{".zapto.org", ".ddns.net", ".hopto.org", ".sytes.net", ".myftp.org", ".myftp.biz", ".servegame.com",
	".serveftp.com", ".servehttp.com", ".redirectme.net", ".servebeer.com", ".serveblog.net", ".servequake.com", ".no-ip.org",
	".no-ip.biz", ".no-ip.info", ".bounceme.net", ".freedynamicdns.net", ".freedynamicdns.org", ".gotdns.ch", ".ddnsking.com"}

func isNoIP(name string) bool {
	name = strings.ToLower(name)
	for _, s := range noIPSuffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// reminder: what to tell the owner about confirming a free No-IP name, if
// anything today.
func (h *health) reminder(now time.Time) string {
	if !isNoIP(h.public) {
		return ""
	}
	conf := h.store.Settings().NameConfirmed
	if conf == "" {
		return fmt.Sprintf("%s is a free No-IP name: No-IP deletes it unless it's confirmed by hand every 30 days. When you've confirmed it, mark the date in the app (the server's view, Daily check), so I can remind you before the next one is due.", h.public)
	}
	d, err := time.ParseInLocation("2006-01-02", conf, now.Location())
	if err != nil {
		return ""
	}
	days := int(now.Sub(d).Hours() / 24)
	switch {
	case days >= 30:
		return fmt.Sprintf("%s was last confirmed %d days ago: No-IP expires it after 30 days and deletes it after 14 more. Confirm or restore it at noip.com now (Dynamic DNS, Confirm), then mark it confirmed in the app.", h.public, days)
	case days >= 23:
		return fmt.Sprintf("Time to confirm %s at noip.com (Dynamic DNS, Confirm): it was last confirmed %d days ago, and it expires after 30. Then mark it confirmed in the app.", h.public, days)
	}
	return ""
}

// ours: whether any of these addresses is this server's.
func (h *health) ours(ips []net.IP) bool {
	own := map[string]bool{}
	for _, a := range h.ownIPs() {
		own[a] = true
	}
	for _, ip := range ips {
		if own[ip.String()] {
			return true
		}
	}
	return false
}

// ownIPs: the addresses this server is reached at: its way out to the
// internet, the router's internet address (at home), and its own.
func (h *health) ownIPs() []string {
	var out []string
	if ip := outboundIP(""); ip != "" {
		out = append(out, ip)
	}
	if h.router != nil {
		if ip := h.router(); ip != "" {
			out = append(out, ip)
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() && !n.IP.IsPrivate() {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

// post puts a message in the report room, as the server's own member.
func (h *health) post(text string) {
	st := h.store.Settings()
	if st.ReportRoom == 0 || !h.store.roomExists(st.ReportRoom) {
		log.Printf("check: (no report room set) %s", strings.ReplaceAll(text, "\n", " | "))
		return
	}
	m, ok := h.store.ByID(st.ReportMember)
	if !ok || st.ReportMember == 0 {
		var err error
		m, _, err = h.store.Join("Eris server", st.ServerPassword, "")
		if err != nil {
			log.Printf("check: couldn't make the server's member: %v", err)
			return
		}
		_ = h.store.UpdateSettings(func(s *Settings) error { s.ReportMember = m.ID; return nil })
		h.hub.memberChanged(m.ID)
	}
	msg, err := h.store.AddMessage(m, st.ReportRoom, text, nil, 0)
	if err != nil {
		log.Printf("check: couldn't post: %v", err)
		return
	}
	h.hub.toRoom(msg.RoomID, encode(map[string]any{"type": "message", "message": msg}))
}
