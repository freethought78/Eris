// eris-server is the Eris dedicated server (DESIGN.md section 3). This first
// build covers what testing between homes needs: joining with a member
// token, who's online, who's streaming, passing connection setup between two
// members' streaming helpers, and collecting stream test results. Text,
// files, voice and LiveKit come later.
//
//	eris-server [-addr :7300] [-data DIR] [-public NAME]
//
// On first run it creates the data folder (default eris-data next to the
// program) and prints the owner code: the first person to join with it
// becomes the owner.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// version is set at release builds (-ldflags "-X main.version=0.1.0").
var version = "0.1.0-dev"

var (
	addr        = flag.String("addr", ":7300", "address to listen on (HTTP and WebSocket)")
	data        = flag.String("data", "", "data folder (default: eris-data next to the program)")
	public      = flag.String("public", "", "this server's internet address or name, for the join link it prints")
	update      = flag.Bool("update", false, "update this program to the latest release on GitHub, then exit")
	noCheck     = flag.Bool("no-update-check", false, "don't check GitHub for newer servers at all")
	autoUpd     = flag.Bool("auto-update", false, "install a newer server and restart into it by itself (off: the hourly check only says one is out; Check for updates in the app installs it)")
	noAuto      = flag.Bool("no-auto-update", false, "the default now; kept so older service files still start")
	every       = flag.Duration("update-every", time.Hour, "how often to check for a newer server (it only says one is out, unless -auto-update)")
	showVer     = flag.Bool("version", false, "print the version and exit")
	_           = flag.Int("media-port", 0, "no longer used (calls go straight between the members' PCs); kept so older service files still start")
	routerF     = flag.String("router", "auto", "ask the router to forward the ports (UPnP or NAT-PMP): yes, no, or auto (yes except for development builds)")
	introF      = flag.Bool("introducer", false, "also introduce friends to servers at home whose routers block the way, on this server's STUN port (link.go)")
	viaF        = flag.String("via", "auto", "the introducer this server registers with, so friends get in whatever the routers: host:port, off, or auto (Eris's own, ft.erischat.net:7300, except for development builds)")
	linkF       = flag.String("link", "", "(run by the app) connect to the server with this certificate fingerprint through the introducer -via, offered on -link-listen")
	linkLn      = flag.String("link-listen", "127.0.0.1:0", "where -link offers the server")
	_           = flag.String("voice", "", "no longer used: calls always go straight between the members' PCs; kept so older service files still start")
	_           = flag.String("livekit-shared", "", "no longer used (servers never carry calls); kept so older service files still start")
	_           = flag.String("livekit-keys", "", "no longer used; kept so older service files still start")
	limitsF     = flag.String("limits", "", "a JSON file of hard ceilings the owner's settings can't exceed: {\"max_storage_gb\": 25, \"max_file_mb\": 250}")
	webF        = flag.String("web", "", "also answer browsers (the web client) as this name (e.g. ft.example.net), on -web-addr with a certificate from Let's Encrypt (accepting its terms); its DNS must point here (web.go)")
	webAddrF    = flag.String("web-addr", ":443", "where -web listens (Let's Encrypt checks the name on 443, or on port 80 when this isn't 443)")
	webAppF     = flag.String("web-app", "https://app.erischat.net", "the web client's address(es), comma-separated, allowed to use this server's API from a browser")
	filesR2F    = flag.String("files-r2", "", "keep files in outside storage (Cloudflare R2 or another S3), encrypted by the apps: the file with its details (DESIGN.md 16.28); nightly backups go there too")
	openBackupF = flag.String("open-backup", "", "decrypt a nightly backup (NAME.db.enc) into NAME.db, with -backup-key, and stop")
	backupKeyF  = flag.String("backup-key", "", "the backup key file for -open-backup (a copy of the data folder's backup.key)")
)

func main() {
	flag.Parse()
	if *showVer {
		fmt.Println(version)
		return
	}
	if *update {
		runUpdate()
		return
	}
	if *openBackupF != "" {
		out, err := openBackup(*openBackupF, *backupKeyF)
		if err != nil {
			fatal("opening the backup: %v", err)
		}
		fmt.Println("opened:", out)
		return
	}
	if *linkF != "" { // a friend's app reaching a server through an introducer
		via := *viaF
		if via == "auto" || via == "off" || via == "" {
			via = defaultIntroducer
		}
		runLink(*linkF, via, *linkLn)
		return
	}
	if os.Getenv(childEnv) == "" {
		runKeeper() // starts the server as its own process, again on each restart
	}
	log.SetOutput(io.MultiWriter(os.Stderr, recent))
	dir := *data
	if dir == "" {
		exe, err := os.Executable()
		if err != nil {
			fatal("%v", err)
		}
		dir = filepath.Join(filepath.Dir(exe), "eris-data")
	}
	if *limitsF != "" {
		b, err := os.ReadFile(*limitsF)
		if err == nil {
			err = json.Unmarshal(b, &limits)
		}
		if err != nil {
			fatal("limits %s: %v", *limitsF, err)
		}
		log.Printf("limits: files up to %d GB in total, %d MB each (%s)", limits.MaxStorageGB, limits.MaxFileMB, *limitsF)
	}
	store, first, err := Open(dir)
	if err != nil {
		fatal("data folder %s: %v", dir, err)
	}
	logFile := newDailyLog(logDir(dir), "server", "log") // its log, in the data folder too (3 days)
	cleanLogs(logDir(dir), time.Now())
	os.Remove(filepath.Join(dir, "server.log")) // from before logs/
	log.SetOutput(io.MultiWriter(os.Stderr, recent, logFile))
	logFileWriter = logFile
	program, _ = thisProgram()
	hub := newHub(store)
	// Rooms that vanish when empty go a minute after the last one leaves
	// (ERIS_ROOM_GRACE: shorter for the tests).
	grace := time.Minute
	if d, err := time.ParseDuration(os.Getenv("ERIS_ROOM_GRACE")); err == nil && d > 0 {
		grace = d
	}
	go hub.sweepRooms(grace)
	ctl := &control{started: time.Now(), dataDir: dir, stop: make(chan string, 1), restart: make(chan string, 1),
		ask: make(chan struct{}, 1), checking: !*noCheck}
	mux := routes(store, hub)
	adminRoutes(mux, store, hub, ctl)
	iconRoutes(mux, store, hub, ctl)
	diagRoutes(mux, store, ctl)

	cert, fingerprint, err := loadCert(dir)
	if err != nil {
		fatal("certificate: %v", err)
	}
	if *filesR2F != "" {
		r2, err := loadR2(*filesR2F, fingerprint)
		if err != nil {
			fatal("files in outside storage: %v", err)
		}
		store.r2 = r2
		log.Printf("files: kept in outside storage (%s, bucket %s), encrypted by the apps", r2.endpoint.Host, r2.bucket)
		if r2.backups != "" {
			go store.backupNightly(r2)
		}
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fatal("%v (is the server already running?)", err)
	}
	if err := ctl.writeControlToken(); err != nil {
		fatal("control token: %v", err)
	}
	// The router forwards the ports, and says the internet address (nat.go).
	tcpPort := ln.Addr().(*net.TCPAddr).Port // (the port asked for, or the one given for :0)
	var intro *introducer
	if *introF {
		intro = startIntroducer() // on the STUN port (link.go)
		log.Printf("introducer: on UDP %d", tcpPort)
	}
	stunServe(tcpPort, intro) // the direct road's hole punching (stun.go)
	// A second port, only for the apps' network check (app netcheck.js):
	// a router that gives one PC a different outside port for each place
	// it talks to shows up as two answers that differ (DESIGN.md 16.3 A).
	stunServe(tcpPort+2, nil)
	var rt *router
	if *routerF == "yes" || (*routerF == "auto" && !devBuild()) {
		rt = openPorts(findRouter, tcpPort, 0)
		rt.openIPv6(findPinholer, stableIPv6()) // (ipv6.go)
	}
	pub := *public
	if pub == "" && rt != nil && rt.ip != "" {
		pub = rt.ip
	} else if pub == "" && rt.open6() {
		// No IPv4 address friends can reach (a provider's shared one, say),
		// but IPv6 open: the join link names it (friends with IPv6 get in).
		pub = "[" + rt.ip6 + "]"
	}
	ctl.router = rt
	// The introducer a server at home registers with (link.go).
	var lh *linkHost
	if via := *viaF; !*introF && via != "off" && !(via == "auto" && devBuild()) { // (an introducer is public itself)
		if via == "auto" {
			via = defaultIntroducer
		}
		var err error
		if lh, err = startLinkHost(tcpPort+3, via, cert, fingerprint); err != nil {
			log.Printf("introducer: can't take friends' connections on UDP %d: %v", tcpPort+3, err)
		} else {
			hub.via = via
		}
	}
	ctl.link = lh
	// Calls go straight between the members' PCs (DESIGN.md 16.25, 16.34):
	// this server carries no one's sound or pictures.
	log.Printf("voice: straight between the members' PCs")
	go hub.countUsage()   // what this server uses, day by day (usage.go)
	go hub.watchLeavers() // whose day to leave has come, who is long gone (leave.go)
	// The daily self-check (health.go), reported in the room the owner picks.
	ctl.health = newHealth(hub, store, dir, *public, func() string {
		if rt == nil {
			return ""
		}
		rt.mu.Lock()
		defer rt.mu.Unlock()
		return rt.ip
	})
	go ctl.health.every(24 * time.Hour)
	packRoutes(mux, store, hub)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	plain := &http.Server{Handler: plainHandler(infoHandler(store)), ReadHeaderTimeout: 10 * time.Second}
	st := store.Settings()
	log.Printf("eris-server %s: %q, data in %s, listening on %s", version, st.Name, dir, *addr)
	host := pub
	if host == "" {
		host = unknownHost
	}
	port := fmt.Sprint(tcpPort)
	ctl.joinLink = fmt.Sprintf("eris://%s:%s#%s", host, port, fingerprint)
	if lh != nil { // apps that can't reach it straight ask the introducer
		ctl.joinLink = fmt.Sprintf("eris://%s:%s?via=%s#%s", host, port, hub.via, fingerprint)
	}
	// What a member's key signature may name as this server (keys.go), and
	// the desktop link the web client passes on with an account (16.36).
	keyNames = []string{fingerprint}
	if *webF != "" {
		keyNames = append(keyNames, "web:"+*webF)
		hub.webName = *webF
		if _, p, _ := net.SplitHostPort(*webAddrF); p != "" && p != "443" {
			hub.webName += ":" + p // (the test server: DESIGN.md 16.37)
		}
	}
	if host != unknownHost {
		hub.joinLink = ctl.joinLink
	}
	say("\n  Join link: %s\n", ctl.joinLink)
	// The name set by hand (-public) is the server's home address: apps
	// that reach it by another (an old name, an IP) move to it (DESIGN.md
	// 16.13). Not an address only the router gave, which may change.
	if *public != "" {
		hub.address = net.JoinHostPort(*public, port)
	}
	if first || st.OwnerCode != "" {
		say("  Owner code (first join only): %s\n", st.OwnerCode)
	}
	if isTerminal(os.Stdout) {
		say("  Close this window to stop the server. Type update to check for a newer one.\n")
		go showStatus(hub, ctl, os.Stdout)
	}
	fmt.Println()

	// Updates: the owner decides when (Check for updates in the app, or
	// "update" typed in the window), since a restart drops everyone's calls
	// for a moment. The hourly check only says a newer server is out;
	// -auto-update installs it by itself, restarting when nobody streams.
	install := *autoUpd && !*noAuto
	if from := updatedFrom(dir); from != "" {
		if newer(version, from) {
			log.Printf("update: now running eris-server %s (was %s)", version, from)
		} else {
			// Never loop: an update that didn't take isn't tried again by itself.
			log.Printf("update: restarted to update from %s but this is still %s; not installing updates by itself until the next start", from, version)
			install = false
		}
	}
	// "update" (typed in the server's window, or the app's Check for
	// updates) checks now, and installs and restarts straight away.
	updated := make(chan found, 1)
	if *noCheck {
		setUpdate(func(u *updateInfo) { u.State = "off" })
	} else {
		periodic := !strings.HasSuffix(version, "-dev") || os.Getenv("ERIS_RELEASES_API") != ""
		go autoUpdate(context.Background(), *every, periodic, install, ctl.ask, updated)
	}
	quietRestart := make(chan string, 1)
	go func() {
		f := <-updated
		for !f.now && hub.liveCount() > 0 {
			time.Sleep(15 * time.Second)
		}
		quietRestart <- f.version
	}()

	// Stopping: closing the window (SIGHUP), Ctrl+C, a kill, the app, or
	// (-exit-with-stdin) whatever runs it closing our stdin. Members' apps
	// see the connection drop and reconnect when it's back.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() { ctl.stop <- "stopped (" + (<-sigs).String() + ")" }()
	// Commands typed in the window (or sent by whatever runs it): stop, update.
	if isTerminal(os.Stdin) {
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				switch strings.TrimSpace(sc.Text()) {
				case "stop":
					ctl.stop <- "stopped (asked to)"
					return
				case "update":
					if *noCheck {
						log.Printf("update: checking is off (-no-update-check)")
						continue
					}
					select {
					case ctl.ask <- struct{}{}:
					default:
					}
				}
			}
		}()
	}
	served := make(chan error, 1)
	var extra chan net.Conn
	if lh != nil {
		extra = lh.conns
	}
	var webSrv *http.Server
	if *webF != "" {
		webSrv = startWeb(*webF, *webAddrF, dir, strings.Split(*webAppF, ","), mux)
	}
	tlsLn, plainLn := splitListen(mergeWith(ln, extra))
	go func() { served <- srv.Serve(tls.NewListener(tlsLn, srv.TLSConfig)) }()
	go func() { _ = plain.Serve(plainLn) }()
	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		hub.closeAll()
		if webSrv != nil {
			_ = webSrv.Shutdown(ctx)
		}
		rt.close()
		_ = srv.Shutdown(ctx)
		_ = plain.Shutdown(ctx)
		ln.Close()
		cancel()
		store.Close()
		ctl.removeControlToken()
	}
	select {
	case err := <-served:
		ctl.removeControlToken()
		fatal("%v", err)
	case why := <-ctl.stop:
		shutdown()
		log.Print(why)
	case why := <-ctl.restart:
		log.Print(why)
		shutdown()
		if err := restartSelf(dir, false); err != nil {
			fatal("couldn't restart: %v", err)
		}
	case v := <-quietRestart:
		log.Printf("update: restarting into eris-server %s (members' apps reconnect by themselves)", v)
		shutdown()
		if err := restartSelf(dir, true); err != nil {
			fatal("update: couldn't start the new server: %v", err)
		}
	}
}

// fatal stops the server with an error. In its own window, the window stays
// open until Enter, so the error can be read.
func fatal(format string, args ...any) {
	log.Printf(format, args...)
	if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
		fmt.Print("\nThe server stopped because of the error above. Press Enter to close this window. ")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}

// routes is the HTTP API (DESIGN.md 3.4).
func infoHandler(store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st := store.Settings()
		writeJSON(w, http.StatusOK, map[string]any{"name": st.Name, "version": version,
			"needs_password": st.ServerPassword != "", "encrypted": true, "icon": st.IconHash})
	}
}

func routes(store *Store, hub *Hub) *http.ServeMux {
	mux := http.NewServeMux()
	keyRoutes(mux, store, hub)
	chatRoutes(mux, store, hub)
	vaultRoutes(mux, store, hub)
	shelfRoutes(mux, store, hub)
	findRoutes(mux, store)
	profileRoutes(mux, store, hub)
	memberRoutes(mux, store, hub)
	emojiRoutes(mux, store, hub)
	mux.HandleFunc("GET /api/info", infoHandler(store))
	mux.HandleFunc("POST /api/join", func(w http.ResponseWriter, r *http.Request) {
		if ip := hostOf(r.RemoteAddr); joinTries.over(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many tries from your address: wait a few minutes"})
			return
		} else {
			joinTries.note(ip)
		}
		var in struct {
			Name      string `json:"name"`
			Password  string `json:"password"`
			OwnerCode string `json:"owner_code"`
			Invite    string `json:"invite"`
			keyProof         // the member's key (keys.go), if their app has one
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		if store.banned(hostOf(r.RemoteAddr)) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errBanned.Error()})
			return
		}
		// A key that's already a member's here signs in as them: one account,
		// never a second one for another device (DESIGN.md 16.36).
		pub := ""
		if in.PubKey != "" {
			var err error
			if pub, err = in.keyProof.check(); err != nil {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
				return
			}
			if m, ok := store.byKey(pub); ok {
				token, err := store.newSession(m.ID)
				if err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "couldn't sign in"})
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"token": token, "member": m})
				return
			}
		}
		m, token, err := store.JoinWith(strings.TrimSpace(in.Name), in.Password, strings.TrimSpace(in.OwnerCode), strings.TrimSpace(in.Invite))
		if err == nil && pub != "" {
			_ = store.setKey(m.ID, pub, false, "")
			m.Key = pub // (everyone's app hears it with their name: vault.go)
		}
		switch {
		case errors.Is(err, errPassword), errors.Is(err, errInvite):
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		case errors.Is(err, errName), errors.Is(err, errNameTaken):
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		case err != nil:
			log.Printf("join: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "couldn't join"})
			return
		}
		log.Printf("%s joined (%s) from %s", m.Name, m.Role, r.RemoteAddr)
		hub.broadcast(encode(map[string]any{"type": "presence", "member": m, "online": false}))
		writeJSON(w, http.StatusOK, map[string]any{"token": token, "member": m})
	})
	mux.HandleFunc("POST /api/tests", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			log.Printf("test result from %s refused: unknown member token", r.RemoteAddr)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		var in struct {
			TestID  string          `json:"test_id"`
			Side    string          `json:"side"`
			Summary json.RawMessage `json:"summary"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil ||
			(in.Side != "host" && in.Side != "player") || len(in.Summary) == 0 {
			log.Printf("test result from %s refused: bad request (%v)", m.Name, err)
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		res, err := store.AddTestResult(m, in.TestID, in.Side, in.Summary)
		if err != nil {
			log.Printf("test result: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "couldn't store it"})
			return
		}
		log.Printf("test %s: %s's %s results stored", in.TestID, m.Name, in.Side)
		hub.broadcast(encode(map[string]any{"type": "test-result", "result": res}))
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/tests", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := authed(store, r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 || limit > 200 {
			limit = 50
		}
		res, err := store.TestResults(limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/ws", hub.serveWS)
	return mux
}

func authed(s *Store, r *http.Request) (Member, bool) {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return Member{}, false
	}
	return s.ByToken(t)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
