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
	media       = flag.Int("media-port", 7301, "UDP port for voice and cameras (LiveKit's media)")
	routerF     = flag.String("router", "auto", "ask the router to forward the ports (UPnP or NAT-PMP): yes, no, or auto (yes except for development builds)")
	owned       = flag.Bool("exit-with-stdin", false, "stop when stdin closes or reads \"stop\" (run by the Eris server dashboard, so the server never outlives it)")
	webDir      = flag.String("browser-dir", "", "serve a browser build and API over local HTTP (publish this port on 127.0.0.1 only)")
	introF      = flag.Bool("introducer", false, "also introduce friends to servers at home whose routers block the way, on this server's STUN port (link.go)")
	viaF        = flag.String("via", "auto", "the introducer this server registers with, so friends get in whatever the routers: host:port, off, or auto (Eris's own, ft.erischat.net:7300, except for development builds)")
	linkF       = flag.String("link", "", "(run by the app) connect to the server with this certificate fingerprint through the introducer -via, offered on -link-listen")
	linkLn      = flag.String("link-listen", "127.0.0.1:0", "where -link offers the server")
	voiceF      = flag.String("voice", "", "how calls' voices go, saved in the settings: direct (straight between the members' PCs, the default) or livekit (through this server's LiveKit)")
	lkShared    = flag.String("livekit-shared", "", "use a LiveKit shared with other Eris servers on this machine, at this address (host:port of its HTTP), instead of starting one")
	lkKeys      = flag.String("livekit-keys", "", "with -livekit-shared: a JSON file with its api_key and api_secret")
	limitsF     = flag.String("limits", "", "a JSON file of hard ceilings the owner's settings can't exceed: {\"max_storage_gb\": 25, \"max_file_mb\": 250}")
	filesR2F    = flag.String("files-r2", "", "keep files in outside storage (Cloudflare R2 or another S3), encrypted by the apps: the file with its details (DESIGN.md 16.28); nightly backups go there too")
	openBackupF = flag.String("open-backup", "", "decrypt a nightly backup (NAME.db.enc) into NAME.db, with -backup-key, and stop")
	backupKeyF  = flag.String("backup-key", "", "the backup key file for -open-backup (a copy of the data folder's backup.key)")
)

func main() {
	flag.Parse()
	browserMode := *webDir != ""
	if browserMode {
		*noCheck = true
	}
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
	if !browserMode && os.Getenv(childEnv) == "" {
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
	go hub.sweepRooms(time.Minute)
	ctl := &control{started: time.Now(), dataDir: dir, stop: make(chan string, 1), restart: make(chan string, 1),
		ask: make(chan struct{}, 1), checking: !*noCheck}
	mux := routes(store, hub)
	if !browserMode {
		adminRoutes(mux, store, hub, ctl)
	} else {
		// Link previews come from each member's own app, never the host
		// (preview.go): here, the browser client's own server on its PC.
		previewRoutes(mux, newPreviews())
	}
	iconRoutes(mux, store, hub, ctl)
	diagRoutes(mux, store, ctl)

	listenAddr := *addr
	if browserMode && strings.HasPrefix(listenAddr, ":") {
		listenAddr = "127.0.0.1" + listenAddr
	}
	var cert tls.Certificate
	var fingerprint string
	if !browserMode {
		cert, fingerprint, err = loadCert(dir)
		if err != nil {
			fatal("certificate: %v", err)
		}
	}
	if *filesR2F != "" && !browserMode {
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
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		fatal("%v (is the server already running?)", err)
	}
	if !browserMode {
		if err := ctl.writeControlToken(); err != nil {
			fatal("control token: %v", err)
		}
	}
	if liveKitBinary() == "" && program != "" && !*noCheck && !devBuild() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		fetchLiveKit(ctx, program)
		cancel()
	}
	// The router forwards the ports, and says the internet address (nat.go).
	tcpPort := ln.Addr().(*net.TCPAddr).Port
	var intro *introducer
	if *introF && !browserMode {
		intro = startIntroducer() // on the STUN port (link.go)
		log.Printf("introducer: on UDP %d", tcpPort)
	}
	if !browserMode {
		stunServe(tcpPort, intro) // the direct road's hole punching (stun.go)
		// A second port, only for the apps' network check (app netcheck.js):
		// a router that gives one PC a different outside port for each place
		// it talks to shows up as two answers that differ (DESIGN.md 16.3 A).
		stunServe(tcpPort+2, nil)
	}
	var rt *router
	if !browserMode && (*routerF == "yes" || (*routerF == "auto" && !devBuild())) {
		rt = openPorts(findRouter, tcpPort, *media)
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
	if via := *viaF; !browserMode && !*introF && via != "off" && !(via == "auto" && devBuild()) { // (an introducer is public itself)
		if via == "auto" {
			via = defaultIntroducer
		}
		var err error
		if lh, err = startLinkHost(tcpPort+3, via, cert, fingerprint); err != nil {
			log.Printf("introducer: can't take friends' connections on UDP %d: %v", tcpPort+3, err)
		} else {
			hub.via = via
			// Their calls go through a relay in this server, over the tunnel (turn.go).
			if ip := net.ParseIP(outboundIP("")); ip != nil {
				if t, err := startTunnelTurn(ip); err != nil {
					log.Printf("introducer: no call relay for friends coming this way: %v", err)
				} else {
					lh.turn, voiceRelay = t, t
				}
			}
		}
	}
	ctl.link = lh
	stunPort := 0
	if !browserMode {
		stunPort = tcpPort // stun.go answers on UDP at the TCP port's number
	}
	// Voice goes straight between the members' PCs (DESIGN.md 16.25):
	// LiveKit is started only when the owner switched back to it.
	if *voiceF == "livekit" || *voiceF == "direct" {
		store.UpdateSettings(func(s *Settings) error { s.VoiceLiveKit = *voiceF == "livekit"; return nil })
	}
	var lk *liveKit
	switch {
	case !store.Settings().VoiceLiveKit:
		lk = &liveKit{events: make(chan struct{}, 1), why: "voice goes straight between the members' PCs (LiveKit not in use)"}
		log.Printf("voice: straight between the members' PCs (LiveKit not started)")
	case *lkShared != "":
		lk = useSharedLiveKit(*lkShared, *lkKeys, fingerprint)
	default:
		lk = startLiveKit(dir, *media, pub, stunPort)
	}
	hub.lk = lk
	go hub.watchCalls() // who is in a call is what the call says (callcheck.go)
	go hub.countUsage() // what this server uses, day by day (usage.go)
	// The daily self-check (health.go), reported in the room the owner picks.
	ctl.health = newHealth(hub, store, dir, *public, func() string {
		if rt == nil {
			return ""
		}
		rt.mu.Lock()
		defer rt.mu.Unlock()
		return rt.ip
	})
	if !browserMode {
		go ctl.health.every(24 * time.Hour)
	}
	voiceRoutes(mux, store, lk)
	packRoutes(mux, store, hub)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	plain := &http.Server{Handler: plainHandler(infoHandler(store)), ReadHeaderTimeout: 10 * time.Second}
	st := store.Settings()
	log.Printf("eris-server %s: %q, data in %s, listening on %s", version, st.Name, dir, listenAddr)
	host := pub
	if host == "" {
		host = unknownHost
	}
	port := strconv.Itoa(tcpPort)
	if browserMode {
		browserHost := net.JoinHostPort("127.0.0.1", port)
		srv.Handler = browserHandler(*webDir, browserHost, mux)
		srv.IdleTimeout = time.Minute
		srv.MaxHeaderBytes = 32 << 10
		say("\n  Browser: http://%s\n", browserHost)
	} else {
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		ctl.joinLink = fmt.Sprintf("eris://%s:%s#%s", host, port, fingerprint)
		if lh != nil { // apps that can't reach it straight ask the introducer
			ctl.joinLink = fmt.Sprintf("eris://%s:%s?via=%s#%s", host, port, hub.via, fingerprint)
		}
		say("\n  Join link: %s\n", ctl.joinLink)
		// The name set by hand (-public) is the server's home address: apps
		// that reach it by another (an old name, an IP) move to it (DESIGN.md
		// 16.13). Not an address only the router gave, which may change.
		if *public != "" {
			hub.address = net.JoinHostPort(*public, port)
		}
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
	if *owned || isTerminal(os.Stdin) {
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
			if *owned {
				ctl.stop <- "stopped: what ran it is gone"
			}
		}()
	}
	served := make(chan error, 1)
	if browserMode {
		go func() { served <- srv.Serve(ln) }()
	} else {
		var extra chan net.Conn
		if lh != nil {
			extra = lh.conns
		}
		tlsLn, plainLn := splitListen(mergeWith(ln, extra))
		go func() { served <- srv.Serve(tls.NewListener(tlsLn, srv.TLSConfig)) }()
		go func() { _ = plain.Serve(plainLn) }()
	}
	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		hub.closeAll()
		lk.stop()
		rt.close()
		voiceRelay.close()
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
		lk.stop()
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
	chatRoutes(mux, store, hub)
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
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		if store.banned(hostOf(r.RemoteAddr)) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errBanned.Error()})
			return
		}
		m, token, err := store.JoinWith(strings.TrimSpace(in.Name), in.Password, strings.TrimSpace(in.OwnerCode), strings.TrimSpace(in.Invite))
		switch {
		case errors.Is(err, errPassword), errors.Is(err, errInvite):
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		case errors.Is(err, errName):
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
