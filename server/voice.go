package main

// Voice and cameras in rooms (DESIGN.md 4.4), through LiveKit, which the
// server runs and manages itself: the host never sees it.
//
//   - livekit-server sits next to this program (the app puts it there); if
//     it's missing, voice is off and everything else works.
//   - Its keys are made on first run (livekit.json in the data folder), its
//     config is written at each start (livekit.yaml), its log goes to
//     livekit.log.
//   - Its signalling goes through this server's own port: /rtc is passed to
//     it. The audio and video use one UDP port (-media-port, 7301).
//   - POST /api/rooms/{id}/voice gives a member who may go in the room a
//     LiveKit access token for that room's voice. Who's in which room's voice
//     goes over the live connection (hub.go), to those who can see the room.

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type liveKit struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	key      string
	secret   string
	httpPort int
	base     string        // where its HTTP (signalling and admin) answers: http://127.0.0.1:httpPort, or a shared one's
	shared   bool          // a LiveKit shared with other Eris servers on this machine (started elsewhere)
	hookPort int           // where LiveKit tells us who joined and left its calls (callcheck.go)
	events   chan struct{} // a call changed (from LiveKit's word)
	heard    sync.Once     // logs LiveKit's first word
	on       bool
	why      string // why voice is off
}

type liveKitKeys struct {
	Key    string `json:"api_key"`
	Secret string `json:"api_secret"`
}

func liveKitBinary() string {
	name := "livekit-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if program != "" {
		if p := filepath.Join(filepath.Dir(program), name); fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func freeLocalPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// startLiveKit starts LiveKit for the server in dir, with media on UDP
// mediaPort, telling players to reach it at public (if given).
func startLiveKit(dir string, mediaPort int, public string, stunPort int) *liveKit {
	lk := &liveKit{events: make(chan struct{}, 1)}
	bin := liveKitBinary()
	if bin == "" {
		lk.why = "livekit-server isn't next to the server program"
		log.Printf("voice: off (%s)", lk.why)
		return lk
	}
	keys, err := loadLiveKitKeys(dir)
	if err != nil {
		lk.why = err.Error()
		log.Printf("voice: off (keys: %v)", err)
		return lk
	}
	lk.key, lk.secret = keys.Key, keys.Secret
	if lk.httpPort, err = freeLocalPort(); err != nil {
		lk.why = err.Error()
		return lk
	}
	lk.base = fmt.Sprintf("http://127.0.0.1:%d", lk.httpPort)
	nodeIP := ""
	if public != "" {
		if ips, err := net.LookupIP(public); err == nil {
			for _, ip := range ips {
				if ip.To4() != nil {
					nodeIP = ip.String()
					break
				}
			}
		}
	}
	if lk.hookPort, err = lk.serveHooks(); err != nil {
		log.Printf("voice: LiveKit can't tell us who joins calls (%v); calls are checked every minute instead", err)
	}
	conf := liveKitConf(lk.httpPort, mediaPort, nodeIP, stunPort, lk.key, lk.secret, lk.hookPort)
	confPath := filepath.Join(dir, "livekit.yaml")
	if err := os.WriteFile(confPath, []byte(conf), 0o600); err != nil {
		lk.why = err.Error()
		return lk
	}
	os.Remove(filepath.Join(dir, "livekit.log")) // from before logs/
	logf := newDailyLog(logDir(dir), "livekit", "log")
	cmd := exec.Command(bin, "--config", confPath)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = childProcAttr() // it goes when we go, however we go (Linux)
	if err := cmd.Start(); err != nil {
		lk.why = err.Error()
		log.Printf("voice: off (couldn't start LiveKit: %v)", err)
		return lk
	}
	lk.cmd = cmd
	go func() {
		err := cmd.Wait()
		lk.mu.Lock()
		was := lk.on
		lk.on, lk.cmd = false, nil
		lk.why = "LiveKit stopped"
		lk.mu.Unlock()
		if was {
			log.Printf("voice: LiveKit stopped (%v); see logs/livekit-*.log in the data folder", err)
		}
	}()
	// Ready when it answers on its port.
	for i := 0; i < 50; i++ {
		resp, err := http.Get(lk.base + "/")
		if err == nil {
			resp.Body.Close()
			lk.mu.Lock()
			lk.on = lk.cmd != nil
			lk.mu.Unlock()
			where := "this PC's addresses"
			if nodeIP != "" {
				where = nodeIP
			}
			log.Printf("voice: on (LiveKit %s, media on UDP %d at %s)", liveKitVersion(bin), mediaPort, where)
			return lk
		}
		time.Sleep(200 * time.Millisecond)
	}
	lk.why = "LiveKit didn't start"
	log.Printf("voice: off (LiveKit didn't start; see logs/livekit-*.log in the data folder)")
	lk.stop()
	return lk
}

// liveKitConf is livekit.yaml. Its rtc part must always keep LiveKit to the
// one real address and our own STUN (onlyLines): without them, calls from
// outside the home broke after restarts, twice (DESIGN.md 15.9, 16.15).
// voice_test.go checks it.
func liveKitConf(httpPort, mediaPort int, nodeIP string, stunPort int, key, secret string, hookPort int) string {
	hook := ""
	if hookPort > 0 {
		hook = fmt.Sprintf("webhook:\n  api_key: %s\n  urls: [\"http://127.0.0.1:%d/lk-hook\"]\n", key, hookPort)
	}
	return fmt.Sprintf(`# Written by eris-server at each start; changes here are lost.
port: %d
bind_addresses: ["127.0.0.1"]
rtc:
  udp_port: %d
  tcp_port: 0
  use_external_ip: false
%s%s
keys:
  %s: %s
logging:
  level: warn
room:
  empty_timeout: 60
%s`, httpPort, mediaPort, nodeIPLine(nodeIP), onlyLines(nodeIP, stunPort), key, secret, hook)
}

// onlyLines keeps LiveKit to the one address this PC reaches the internet
// from, and gives apps this server's own STUN (stun.go) instead of
// LiveKit's built-in Google and Twilio ones.
//
// Left to itself LiveKit opens the media port on every address the PC has
// (Docker's, a VPN's, Hyper-V's...), advertises them all as node_ip, and
// serves each caller from just one of them, chosen afresh at each start.
// When the choice fell on a Docker address, members outside the home got no
// answer: their checks arrived on the real address, where nothing listened
// for them, and LiveKit's own checks left through Docker, which rewrote
// their port. The host's own PC reaches Docker's address directly, so it
// kept working. That's how an update's restart broke calls from outside
// (0.10.0, and very likely 0.7.0) while nothing in the code had changed.
func onlyLines(nodeIP string, stunPort int) string {
	var b strings.Builder
	var inc []string
	if ip := outboundIP(nodeIP); ip != "" {
		inc = append(inc, fmt.Sprintf("%q", ip+"/32"))
	}
	if ip6 := stableIPv6(); ip6 != "" && len(inc) > 0 {
		inc = append(inc, fmt.Sprintf("%q", ip6+"/128")) // friends with IPv6 (ipv6.go)
	}
	if len(inc) > 0 {
		fmt.Fprintf(&b, "\n  ips:\n    includes: [%s]", strings.Join(inc, ", "))
	}
	if nodeIP != "" && stunPort > 0 {
		fmt.Fprintf(&b, "\n  stun_servers: [\"%s\"]", net.JoinHostPort(nodeIP, strconv.Itoa(stunPort)))
	}
	return b.String()
}

// outboundIP is this PC's own address on the way to the internet (to the
// server's public address if known): the routing table's answer; nothing is
// sent. "" when it's a loopback address or can't be worked out.
func outboundIP(public string) string {
	target := public
	if target == "" {
		target = "192.0.2.1" // any internet address: only the route is asked for
	}
	c, err := net.Dial("udp4", net.JoinHostPort(target, "9"))
	if err != nil {
		return ""
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || a.IP.IsLoopback() || a.IP.IsUnspecified() {
		return ""
	}
	return a.IP.String()
}

func nodeIPLine(ip string) string {
	if ip == "" {
		return ""
	}
	return "  node_ip: " + ip
}

func liveKitVersion(bin string) string {
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return "?"
	}
	f := strings.Fields(string(out))
	return f[len(f)-1]
}

func loadLiveKitKeys(dir string) (liveKitKeys, error) {
	p := filepath.Join(dir, "livekit.json")
	var k liveKitKeys
	if b, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(b, &k); err == nil && k.Key != "" && len(k.Secret) >= 32 {
			return k, nil
		}
	}
	k = liveKitKeys{Key: "eris-" + randomToken(6), Secret: randomToken(32)}
	b, _ := json.MarshalIndent(k, "", "  ")
	return k, os.WriteFile(p, b, 0o600)
}

func (lk *liveKit) stop() {
	if lk.shared {
		return // (not ours to stop)
	}
	lk.mu.Lock()
	cmd := lk.cmd
	lk.on = false
	lk.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = stopChild(cmd.Process)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 30; i++ {
			lk.mu.Lock()
			gone := lk.cmd == nil
			lk.mu.Unlock()
			if gone {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		close(done)
	}()
	<-done
	_ = cmd.Process.Kill()
}

func (lk *liveKit) enabled() (bool, string) {
	lk.mu.Lock()
	defer lk.mu.Unlock()
	return lk.on, lk.why
}

// token is a LiveKit access token for member m in a room's voice: a JWT
// signed with the server's LiveKit secret.
//
// With live, it's for the member's streaming helper instead (Go Live and
// whole-screen shares, encoded on the graphics card): its own participant,
// "<id>~live", which the app shows as the member's share, not as a person.
// It publishes the picture and takes players' controllers over data.
//
// sources are what it may send: "microphone" when the member's roles let
// them speak (perms.go), nothing else (cameras and shares go peer to peer).
func (lk *liveKit) token(m Member, roomID int64, ttl time.Duration, live bool, sources []string) (string, error) {
	if lk.secret == "" {
		return "", errors.New("voice is off")
	}
	now := time.Now()
	sub := strconv.FormatInt(m.ID, 10)
	if live {
		sub += liveSuffix
	}
	claims := map[string]any{
		"iss":  lk.key,
		"sub":  sub,
		"name": m.Name,
		"nbf":  now.Add(-10 * time.Second).Unix(),
		"exp":  now.Add(ttl).Unix(),
		"video": map[string]any{
			"room": voiceRoom(roomID), "roomJoin": true,
			"canPublish": len(sources) > 0, "canPublishSources": sources, "canSubscribe": !live, "canPublishData": true,
		},
	}
	return signJWT(claims, lk.secret)
}

// setSources changes what someone already in a call may send (the mic
// queue: queue.go), through LiveKit's admin API.
func (lk *liveKit) setSources(roomID int64, identity string, sources []string) error {
	names := map[string]string{"microphone": "MICROPHONE", "camera": "CAMERA", "screen_share": "SCREEN_SHARE", "screen_share_audio": "SCREEN_SHARE_AUDIO"}
	src := []string{}
	for _, s := range sources {
		src = append(src, names[s])
	}
	return lk.admin("UpdateParticipant", map[string]any{"room": voiceRoom(roomID), "identity": identity,
		"permission": map[string]any{"canSubscribe": true, "canPublish": len(src) > 0, "canPublishData": true, "canPublishSources": src}},
		map[string]any{"room": voiceRoom(roomID), "roomAdmin": true}, nil)
}

// admin calls LiveKit's RoomService (on this PC only) with a short-lived
// token carrying grant, and decodes its answer into out (if not nil).
func (lk *liveKit) admin(method string, body any, grant map[string]any, out any) error {
	if lk.secret == "" {
		return errors.New("voice is off")
	}
	now := time.Now()
	tok, err := signJWT(map[string]any{"iss": lk.key, "sub": "eris-server", "nbf": now.Add(-10 * time.Second).Unix(), "exp": now.Add(time.Minute).Unix(),
		"video": grant}, lk.secret)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", lk.base+"/twirp/livekit.RoomService/"+method, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("LiveKit answered %d: %s", resp.StatusCode, b)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
	}
	return nil
}

// voiceRelay: the call's relay for friends coming through an introducer
// (turn.go), or nil.
var voiceRelay *tunnelTurn

// liveSuffix marks a member's streaming helper in a call.
const liveSuffix = "~live"

func voiceRoom(roomID int64) string { return fmt.Sprintf("%sroom-%d", roomPrefix, roomID) }

// roomPrefix keeps this server's calls apart from other servers' in a shared
// LiveKit ("" with a LiveKit of its own).
var roomPrefix = ""

// useSharedLiveKit: a LiveKit shared by several Eris servers on one machine
// (DESIGN.md 16.24, audit 5), started elsewhere, at addr (its HTTP), with
// the API key and secret in keysFile. One LiveKit costs 47-80 MB doing
// nothing; shared, that's paid once. This server's calls are named with
// its own prefix (from its certificate), and it never touches others'.
func useSharedLiveKit(addr, keysFile, fingerprint string) *liveKit {
	lk := &liveKit{events: make(chan struct{}, 1), shared: true, base: "http://" + addr}
	var keys liveKitKeys
	b, err := os.ReadFile(keysFile)
	if err == nil {
		err = json.Unmarshal(b, &keys)
	}
	if err != nil || keys.Key == "" || keys.Secret == "" {
		lk.why = fmt.Sprintf("the shared LiveKit's keys (%s) can't be read", keysFile)
		log.Printf("voice: off (%s)", lk.why)
		return lk
	}
	lk.key, lk.secret = keys.Key, keys.Secret
	roomPrefix = "s" + strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(fingerprint))[:10] + "-"
	if resp, err := (&http.Client{Timeout: 5 * time.Second}).Get(lk.base + "/"); err != nil {
		lk.why = "the shared LiveKit at " + addr + " doesn't answer"
		log.Printf("voice: off (%s)", lk.why)
		return lk
	} else {
		resp.Body.Close()
	}
	lk.on = true
	log.Printf("voice: on (a LiveKit shared with other servers, at %s; this server's calls are %s*)", addr, roomPrefix)
	return lk
}

func signJWT(claims map[string]any, secret string) (string, error) {
	enc := base64.RawURLEncoding
	h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	c, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := enc.EncodeToString(h) + "." + enc.EncodeToString(c)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(unsigned))
	return unsigned + "." + enc.EncodeToString(mac.Sum(nil)), nil
}

// voiceRoutes: the token, and LiveKit's signalling through this port.
func voiceRoutes(mux *http.ServeMux, store *Store, lk *liveKit) {
	mux.HandleFunc("POST /api/rooms/{id}/voice", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if !store.roomExists(id) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such room"})
			return
		}
		if !store.CanAccess(m, id) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errLocked.Error()})
			return
		}
		if on, why := lk.enabled(); !on {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "voice is off on this server (" + why + ")"})
			return
		}
		// A helper's own place in the call (an older app's Go Live): nothing
		// but voices goes through the call now (DESIGN.md 15.10).
		if r.URL.Query().Get("live") == "1" {
			writeJSON(w, http.StatusGone, map[string]any{"error": "shares go peer to peer now: update Eris"})
			return
		}
		cp := store.callPerms(m, id) // the room's own permissions, if it has any (perms.go)
		if cp&PermConnect == 0 {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "your roles don't let you do that in calls here"})
			return
		}
		t, err := lk.token(m, id, 6*time.Hour, false, sourcesFor(cp))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		out := map[string]any{"token": t, "room": voiceRoom(id)}
		if voiceRelay != nil { // for apps reaching us through an introducer (turn.go)
			u, p := voiceRelay.creds(strconv.FormatInt(m.ID, 10))
			out["turn"] = map[string]string{"username": u, "credential": p}
		}
		writeJSON(w, http.StatusOK, out)
	})
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			target, _ := url.Parse(lk.base)
			pr.SetURL(target)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "voice is off on this server", http.StatusServiceUnavailable)
		},
	}
	mux.Handle("/rtc", proxy)
	mux.Handle("/rtc/", proxy)
}
