package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Voice tokens: signed with the server's LiveKit secret, for the right room;
// only for members who may go in the room; refused while voice is off.
func TestVoiceAccess(t *testing.T) {
	s, owner, other := chatStore(t)
	_, memberTok, _ := s.Join("Member2", "", "") // a plain member
	rooms, _ := s.Rooms(owner)
	lobby := rooms[0].ID
	secret, _ := s.CreateRoom(Member{Role: "owner"}, RoomSettings{Name: "secret", Private: "list"})
	_ = other

	lk := &liveKit{key: "k", secret: strings.Repeat("s", 32)}
	tok, err := lk.token(owner, lobby, 0, false, []string{"microphone"})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	mac := hmac.New(sha256.New, []byte(lk.secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) != parts[2] {
		t.Fatal("the token isn't signed with the LiveKit secret")
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iss, Sub, Name string
		Video          struct{ Room string }
	}
	json.Unmarshal(b, &c)
	if c.Iss != "k" || c.Name != owner.Name || c.Video.Room != voiceRoom(lobby) {
		t.Fatalf("claims: %+v", c)
	}

	mux := http.NewServeMux()
	voiceRoutes(mux, s, lk)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	post := func(tok string, room int64) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/rooms/"+itoa(room)+"/voice", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(memberTok, lobby); code != http.StatusServiceUnavailable {
		t.Fatalf("voice off: %d", code)
	}
	lk.on = true
	if code := post(memberTok, lobby); code != 200 {
		t.Fatalf("a member in an open room: %d", code)
	}
	if code := post(memberTok, secret); code != http.StatusForbidden {
		t.Fatalf("a member not on a private room's list: %d", code)
	}
	if code := post("nobody", lobby); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

// bridgeIPs: this PC's addresses on container and virtual-machine networks
// (Docker, Podman, libvirt, Hyper-V/WSL), the kind LiveKit once served
// callers from.
func bridgeIPs(t *testing.T) []string {
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, i := range ifs {
		n := strings.ToLower(i.Name)
		if !(strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") || strings.HasPrefix(n, "virbr") ||
			strings.HasPrefix(n, "cni") || strings.HasPrefix(n, "podman") || strings.HasPrefix(n, "vethernet")) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

// Calls from outside the home broke twice after a server restart, because
// LiveKit served callers from a Docker address (DESIGN.md 15.9). That must
// never come back (16.15): livekit.yaml always keeps LiveKit to the one
// address this PC reaches the internet from, never a bridge's, and gives
// apps our own STUN, never Google's or Twilio's.
func TestLiveKitKeptToTheRealAddress(t *testing.T) {
	ip := outboundIP("")
	if ip == "" {
		t.Skip("no route to the internet on this PC")
	}
	bridges := bridgeIPs(t)
	t.Logf("real address %s; bridge addresses here: %v", ip, bridges)
	for _, b := range bridges {
		if b == ip {
			t.Fatalf("the address LiveKit is kept to (%s) is a bridge's", ip)
		}
	}
	for _, node := range []string{"", "203.0.113.5"} {
		conf := liveKitConf(40000, 7301, node, 7300, "k", "s", 0)
		real := outboundIP(node)
		if !strings.Contains(conf, "\n  ips:\n    includes: [\""+real+"/32\"]") {
			t.Fatalf("node %q: LiveKit isn't kept to %s:\n%s", node, real, conf)
		}
		if !strings.Contains(conf, "use_external_ip: false") {
			t.Fatalf("node %q: LiveKit may look up its address elsewhere:\n%s", node, conf)
		}
		for _, bad := range append([]string{"google", "twilio"}, bridges...) {
			if strings.Contains(strings.ToLower(conf), bad) {
				t.Fatalf("node %q: %q in livekit.yaml:\n%s", node, bad, conf)
			}
		}
		if node != "" && !strings.Contains(conf, `stun_servers: ["203.0.113.5:7300"]`) {
			t.Fatalf("our own STUN missing:\n%s", conf)
		}
	}
}
