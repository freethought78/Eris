package main

// Running the server from the app (DESIGN.md 3.1): the owner's controls,
// what the server shows in its own terminal window, and its recent log.
//
// Controls, for the owner (their member token, from any PC) or the app on
// the same PC (the control token, a new one each start, in the data folder
// where only this PC's user can read it):
//
//	GET  /api/admin/status   name, version, uptime, who's online, update state, join link
//	GET  /api/admin/log      the last lines of the log
//	POST /api/admin/stop     stop the server (its window closes)
//	POST /api/admin/restart  restart it (members' apps reconnect)
//	POST /api/admin/update   check for a newer server now; installs and restarts if there is one
//	POST /api/admin/settings storage limits and the daily check's room and name date (DESIGN.md 16.5, 16.12)
//	POST /api/admin/check    run the daily self-check now (health.go)

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// --- Update state, shown in the window and to the app ---

type updateInfo struct {
	State   string `json:"state"`   // idle, checking, latest, available, downloaded, error, off
	Latest  string `json:"latest"`  // the newest release seen
	Checked int64  `json:"checked"` // unix ms of the last check
	Error   string `json:"error,omitempty"`
}

var (
	updMu sync.Mutex
	upd   = updateInfo{State: "idle"}
)

func setUpdate(f func(u *updateInfo)) {
	updMu.Lock()
	f(&upd)
	updMu.Unlock()
}

func updateNow() updateInfo {
	updMu.Lock()
	defer updMu.Unlock()
	return upd
}

// --- The recent log ---

type logRing struct {
	mu    sync.Mutex
	lines []string
	part  string
}

var recent = &logRing{}

func (l *logRing) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	text := l.part + string(b)
	parts := strings.Split(text, "\n")
	l.part = parts[len(parts)-1]
	for _, p := range parts[:len(parts)-1] {
		if strings.TrimSpace(p) != "" {
			l.lines = append(l.lines, p)
		}
	}
	if n := len(l.lines); n > 300 {
		l.lines = append([]string(nil), l.lines[n-300:]...)
	}
	return len(b), nil
}

func (l *logRing) Lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// say prints to the window and the recent log (and the log file).
func say(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	fmt.Print(s)
	if logFileWriter != nil {
		logFileWriter.Write([]byte(s))
	}
	recent.Write([]byte(s))
}

// logFileWriter is the server's log file, for say (main.go sets it).
var logFileWriter io.Writer

// --- Controls ---

type control struct {
	token    string
	started  time.Time
	joinLink string    // with unknownHost when the outside address isn't known (yet)
	router   *router   // the router's forwards (nat.go), or nil
	link     *linkHost // registered with an introducer (link.go), or nil
	dataDir  string
	stop     chan string
	restart  chan string
	ask      chan struct{}
	checking bool    // update checks are on
	health   *health // the daily self-check (health.go), once started
}

// writeControlToken makes this run's control token, for the app on this PC.
func (c *control) writeControlToken() error {
	c.token = randomToken(24)
	return os.WriteFile(filepath.Join(c.dataDir, "control-token"), []byte(c.token+"\n"), 0o600)
}

func (c *control) removeControlToken() {
	os.Remove(filepath.Join(c.dataDir, "control-token"))
}

func (c *control) allowed(store *Store, r *http.Request) bool {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	if c.token != "" && subtle.ConstantTimeCompare([]byte(t), []byte(c.token)) == 1 {
		return true
	}
	m, ok := store.ByToken(t)
	return ok && m.Role == "owner"
}

func adminRoutes(mux *http.ServeMux, store *Store, hub *Hub, c *control) {
	guard := func(f http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !c.allowed(store, r) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "only the server's owner can do that"})
				return
			}
			f(w, r)
		}
	}
	mux.HandleFunc("GET /api/admin/status", guard(func(w http.ResponseWriter, r *http.Request) {
		st := store.Settings()
		writeJSON(w, http.StatusOK, map[string]any{
			"name": st.Name, "version": version, "started": c.started.UnixMilli(),
			"online": hub.onlineNames(), "live": hub.liveCount(), "update": updateNow(),
			"join_link": c.currentLink(), "router": c.router.status(), "link": c.link.status(), "owner_code": st.OwnerCode, "data": c.dataDir, "pid": os.Getpid(),
			"vpn": vpnGuess(), "storage": storageView(store), "checks": checksView(store, c), "modules": modulesView(store),
			"invite_only": st.InviteOnly, "inactive": map[string]any{"days": st.InactiveDays, "soon": store.quiet(time.Now(), clearNotice)},
		})
	}))
	// Usage (usage.go): the last 30 days, and the files stored now.
	mux.HandleFunc("GET /api/admin/usage", guard(func(w http.ResponseWriter, r *http.Request) {
		store.flushUsage(time.Now())
		days, err := store.Usage(30)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"days": days, "stored_bytes": store.filesSize()})
	}))
	// Invites (invites.go): made, listed and taken back by the owner and admins.
	mux.HandleFunc("GET /api/admin/invites", guard(func(w http.ResponseWriter, r *http.Request) {
		list, err := store.Invites()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	mux.HandleFunc("POST /api/admin/invites", guard(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Hours int `json:"hours"`
			Uses  int `json:"uses"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "send hours and uses as JSON"})
			return
		}
		m, _ := authed(store, r)
		inv, err := store.CreateInvite(m, in.Hours, in.Uses)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, inv)
	}))
	mux.HandleFunc("DELETE /api/admin/invites/{code}", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := store.RevokeInvite(r.PathValue("code")); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	}))
	mux.HandleFunc("POST /api/admin/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			MessageDays   *int      `json:"message_retention_days"`
			FileDays      *int      `json:"file_retention_days"`
			MaxFileMB     *int      `json:"max_file_mb"`
			MaxStorageGB  *int      `json:"max_storage_gb"`
			ReportRoom    *int64    `json:"report_room"`
			NameConfirmed *string   `json:"name_confirmed"`
			InviteOnly    *bool     `json:"invite_only"`
			Modules       *[]string `json:"modules"`
			InactiveDays  *int      `json:"inactive_days"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "send the settings as JSON"})
			return
		}
		err := store.UpdateSettings(func(s *Settings) error {
			in2 := func(p *int, lo, hi int, what string, set func(int)) error {
				if p == nil {
					return nil
				}
				if *p < lo || *p > hi {
					return fmt.Errorf("%s: from %d to %d", what, lo, hi)
				}
				set(*p)
				return nil
			}
			if err := in2(in.MessageDays, 0, 36500, "days messages are kept (0: not stored)", func(v int) { s.MessageRetentionDays = &v }); err != nil {
				return err
			}
			if err := in2(in.FileDays, 0, 36500, "days files are kept (0: no age limit)", func(v int) { s.FileRetentionDays = &v }); err != nil {
				return err
			}
			if err := in2(in.MaxFileMB, 1, clampTo(100000, limits.MaxFileMB), "largest file in MB (this server's limit)", func(v int) { s.MaxFileMB = v }); err != nil {
				return err
			}
			if err := in2(in.MaxStorageGB, 1, clampTo(100000, limits.MaxStorageGB), "files in total, in GB (this server's limit)", func(v int) { s.MaxStorageGB = v }); err != nil {
				return err
			}
			if in.ReportRoom != nil {
				if *in.ReportRoom != 0 && !store.roomExists(*in.ReportRoom) {
					return errors.New("no such room")
				}
				s.ReportRoom = *in.ReportRoom
			}
			if in.NameConfirmed != nil {
				if *in.NameConfirmed != "" {
					d, err := time.Parse("2006-01-02", *in.NameConfirmed)
					if err != nil || d.After(time.Now().Add(24*time.Hour)) {
						return errors.New("the date the name was confirmed: like 2026-12-01, not in the future")
					}
				}
				s.NameConfirmed = *in.NameConfirmed
			}
			if in.InviteOnly != nil && !store.locked() { // (else it goes by the community's record: vault.go)
				s.InviteOnly = *in.InviteOnly
			}
			if in.InactiveDays != nil && *in.InactiveDays != s.InactiveDays {
				if d := *in.InactiveDays; d != 0 && (d < 30 || d > 3650) {
					return errors.New("members are cleared out after 30 days to 10 years, or never (0)")
				}
				s.InactiveDays, s.InactiveSince = *in.InactiveDays, dayOf(time.Now())
			}
			if in.Modules != nil {
				if err := setModules(s, *in.Modules); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		st := store.Settings()
		hub.broadcast(encode(map[string]any{"type": "server", "server": map[string]any{"name": st.Name, "icon": st.IconHash, "max_file_mb": st.maxFile() >> 20, "modules": store.modules()}}))
		if in.Modules != nil {
			hub.modulesChanged()
		}
		writeJSON(w, http.StatusOK, map[string]any{"storage": storageView(store), "checks": checksView(store, c), "modules": modulesView(store), "inactive": map[string]any{"days": st.InactiveDays, "soon": store.quiet(time.Now(), clearNotice)}})
	}))
	mux.HandleFunc("POST /api/admin/check", guard(func(w http.ResponseWriter, r *http.Request) {
		if c.health == nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "the daily check isn't running on this server"})
			return
		}
		c.health.run()
		writeJSON(w, http.StatusOK, checksView(store, c))
	}))
	mux.HandleFunc("GET /api/admin/log", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, recent.Lines())
	}))
	mux.HandleFunc("POST /api/admin/stop", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); c.stop <- "stopped from the app" }()
	}))
	mux.HandleFunc("POST /api/admin/restart", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); c.restart <- "restarted from the app" }()
	}))
	mux.HandleFunc("POST /api/admin/update", guard(func(w http.ResponseWriter, r *http.Request) {
		if !c.checking {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "update checks are off on this server (-no-update-check)"})
			return
		}
		select {
		case c.ask <- struct{}{}:
		default:
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
}

// --- The window ---

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// statusLine is the server at a glance.
func statusLine(hub *Hub, c *control) string {
	names := hub.onlineNames()
	who := "nobody online"
	if len(names) > 0 {
		who = fmt.Sprintf("%d online: %s", len(names), strings.Join(names, ", "))
	}
	if n := hub.liveCount(); n > 0 {
		who += fmt.Sprintf(" · %d streaming", n)
	}
	u := updateNow()
	upd := ""
	switch u.State {
	case "checking":
		upd = "checking for updates"
	case "latest":
		upd = "up to date"
	case "available":
		upd = u.Latest + " is out"
	case "downloaded":
		upd = u.Latest + " downloaded, installing"
	case "error":
		upd = "update check failed"
	}
	if upd != "" {
		upd = " · " + upd
	}
	return fmt.Sprintf("● running %s · up %s · %s%s", version, uptime(time.Since(c.started)), who, upd)
}

func uptime(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// showStatus keeps the window's title and a status line current, in a
// terminal: a line when something changes (who's online, streaming,
// updates), and the title always.
func showStatus(hub *Hub, c *control, out io.Writer) {
	last := ""
	for {
		s := statusLine(hub, c)
		// The uptime changes every minute; only print when the rest does.
		key := s[strings.Index(s, " · up "):]
		key = key[strings.Index(key[1:], "·")+1:]
		if key != last {
			fmt.Fprintf(out, "\033[1;32m%s\033[0m\n", s)
			last = key
		}
		online := len(hub.onlineNames())
		fmt.Fprintf(out, "\033]0;Eris server · %d online · close this window to stop it\007", online)
		time.Sleep(2 * time.Second)
	}
}

// storageView: the storage settings, for the owner's view.
func storageView(store *Store) map[string]any {
	st := store.Settings().withDefaults()
	kept, _ := store.kept()
	return map[string]any{"message_retention_days": *st.MessageRetentionDays, "file_retention_days": *st.FileRetentionDays,
		"max_file_mb": st.maxFile() >> 20, "max_storage_gb": st.maxStorage() >> 30, "used_bytes": store.filesSize(), "kept_bytes": kept,
		"limits": limits} // the machine's ceilings (0: none)
}

// checksView: the daily check's settings and last result.
func checksView(store *Store, c *control) map[string]any {
	st := store.Settings()
	out := map[string]any{"report_room": st.ReportRoom, "name_confirmed": st.NameConfirmed, "on": c.health != nil}
	if c.health != nil {
		out["name"] = c.health.public
		out["no_ip"] = isNoIP(c.health.public)
		out["last"] = c.health.Report()
	}
	return out
}

func (h *Hub) onlineNames() []string {
	h.mu.Lock()
	ids := make([]int64, 0, len(h.clients))
	for id, cs := range h.clients {
		if len(cs) > 0 {
			ids = append(ids, id)
		}
	}
	h.mu.Unlock()
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if m, ok := h.store.ByID(id); ok {
			names = append(names, m.Name)
		}
	}
	sort.Strings(names)
	return names
}

// unknownHost stands in the join link until the outside address is known.
const unknownHost = "this-pc's-address"

// currentLink: the join link, with this PC's real outside address once the
// introducer has told it (link.go) where the router didn't (Dev Notes #241).
func (c *control) currentLink() string {
	if !strings.Contains(c.joinLink, unknownHost) {
		return c.joinLink
	}
	if ip := c.link.publicIP(); ip != "" {
		return strings.Replace(c.joinLink, unknownHost, ip, 1)
	}
	return c.joinLink
}
