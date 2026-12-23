package main

// The direct road (playing through the call, straight between the two PCs):
// a player in the call who has been let in also connects to this helper
// directly, and gets the very frames the call gets (one encoder for both),
// with the game's sound, while their controller, reports and pings come
// back the same way. The call's relay is left out both ways, which is
// time saved on every frame and every press. The app falls back to the
// call when this can't connect (stream.svelte.js, direct.svelte.js).
//
// Reaching this PC, two ways at once: its own UDP port (-udp-port + 1),
// which the home router is asked to forward (UPnP or NAT-PMP, package
// portmap), with the router's internet address offered to players; and
// hole punching, both sides asking the Eris server's own STUN answer
// (server/stun.go) which address their router gives them. Nothing is
// relayed and no outside server is asked anything. When neither gets
// through, the player stays on the call.
//
// While someone plays directly and nobody watches through the call, the
// frames aren't sent to the call at all (the host's upload carries only
// the direct copy); a new watcher's request for a picture (or its report)
// brings the call's copy back within a frame.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/freethought78/eris/helper/internal/avenc"
	"github.com/freethought78/eris/helper/internal/portmap"
	"github.com/freethought78/eris/helper/internal/sig"
)

type lkDirect struct {
	who   string
	pc    *webrtc.PeerConnection
	video *webrtc.TrackLocalStaticRTP // paced (directpace.go)
	sound *webrtc.TrackLocalStaticSample
	open  bool // connected (p.mu)

	// A watcher's app reports its PC with its offer (the sharer's own
	// preview doesn't): the first one's line is tested (upfront.go).
	viewer  bool
	specs   viewerSpecs
	probe   chan *webrtc.DataChannel // their eris-probe channel, once open
	lineKey string                   // whose line the stream was planned on (lines.go)
	lossSum float64                  // their loss reports, to judge it by
	lossN   int
	replies chan []byte // ...and what they answer on it
}

var (
	directMu   sync.Mutex
	directNet  *sig.Net
	directAPI  *webrtc.API // players: never a re-send
	directView *webrtc.API // viewers of a share: lost packets sent again (sig.ViewerCodec)
	directErr  error
	directFwd  *portmap.Forward
	directDone bool
	directOver bool          // the helper is ending (directClose)
	routerSaid chan struct{} // closed once the router has answered, or hasn't
	routerAt   time.Time     // when it was asked
	routerUDP  = portmap.UDP // (a test's own router)
)

// routerWait: how long after the router was asked anyone waits for it. One
// that forwards ports says so well within this; one that doesn't can take 6
// seconds to say nothing, and the first viewer used to wait for all of it
// (DESIGN.md 16.50).
const routerWait = time.Second

// directSetup makes the direct road's WebRTC setup once: its port, and the
// router asked to forward it, whose internet address is offered from when it
// agrees. It gives the players' API and the viewers' (both on that port).
func directSetup() (*webrtc.API, *webrtc.API, error) {
	directMu.Lock()
	if !directDone {
		directDone = true
		port := 0
		if *udpPort > 0 {
			port = *udpPort + 1
		}
		// -public: the app's idea of our address (it may need forwarding by hand).
		directNet, directErr = sig.Open(sig.Options{NetProfile: *netSim, UDPPort: port, Iface: *iface, CallCodec: true})
		if directErr == nil {
			directAPI, directView, directErr = directNet.APIs(*public)
		}
		routerSaid, routerAt = make(chan struct{}), time.Now()
		if directErr == nil && port > 0 && *useRouter {
			go askRouter(port)
		} else {
			close(routerSaid)
		}
	}
	said, asked := routerSaid, routerAt
	directMu.Unlock()
	select {
	case <-said:
	case <-time.After(time.Until(asked.Add(routerWait))):
	}
	directMu.Lock()
	defer directMu.Unlock()
	return directAPI, directView, directErr
}

// askRouter asks for the port's forward; once it's there, whoever connects
// from then on is offered the router's internet address too.
func askRouter(port int) {
	defer close(routerSaid)
	f, err := routerUDP(port, 4*time.Second)
	if err != nil {
		log.Printf("direct: the router didn't forward UDP %d (%v): others connect without it", port, err)
		return
	}
	directMu.Lock()
	defer directMu.Unlock()
	if directOver {
		go f.Close()
		return
	}
	directFwd = f
	log.Printf("direct: the router (%s) forwards UDP %d; players reach %s (after %.1f s)", f.Kind, port, f.IP, time.Since(routerAt).Seconds())
	if plain, view, err := directNet.APIs(f.IP); err != nil {
		log.Printf("direct: the router's address can't be offered: %v", err)
	} else {
		directAPI, directView = plain, view
	}
}

// directClose takes the router's forward down (the helper is ending).
func directClose() {
	directMu.Lock()
	defer directMu.Unlock()
	directOver = true
	if directFwd != nil {
		directFwd.Close()
		directFwd = nil
	}
}

// directOffer answers a player's offer for the direct road.
// stunURL is the Eris server's own STUN answer (server/stun.go): with it,
// this PC also offers the address its router opens for the server, which
// lets a player through routers that forward nothing (hole punching).
func (p *lkPub) directOffer(peer int64, offer, stunURL string, specs json.RawMessage) (string, error) {
	api, viewAPI, err := directSetup()
	if err != nil {
		return "", err
	}
	// A viewer (their app sends its screen's specs; a player's doesn't):
	// their lost packets are sent again when they ask.
	var specs0 viewerSpecs
	viewer := len(specs) > 0 && string(specs) != "null" && json.Unmarshal(specs, &specs0) == nil
	if viewer && *resendF {
		api = viewAPI
	}
	who := strconv.FormatInt(peer, 10)
	p.mu.Lock()
	// Anyone the app sends (it checks they're in our call).
	allowed := p.p2p
	old := p.direct[who]
	p.mu.Unlock()
	if !allowed {
		return "", errors.New("not streaming to them")
	}
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: sig.ICEServers(stunURL)})
	if err != nil {
		return "", err
	}
	d := &lkDirect{who: who, pc: pc, probe: make(chan *webrtc.DataChannel, 1), replies: make(chan []byte, 4), viewer: viewer, specs: specs0}
	if d.video, err = webrtc.NewTrackLocalStaticRTP(sig.CallCodec, "video", "eris-direct"); err != nil {
		pc.Close()
		return "", err
	}
	sender, err := pc.AddTrack(d.video)
	if err != nil {
		pc.Close()
		return "", err
	}
	go func() { // a lost picture: a keyframe on the next frame
		for {
			pkts, _, err := sender.ReadRTCP()
			if err != nil {
				return
			}
			for _, pk := range pkts {
				switch pk.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					p.keyframe()
				}
			}
		}
	}()
	if *gameSound && strings.Contains(offer, "m=audio") {
		// Its own stream: never lip-synced with the picture, which would hold
		// the picture back to the sound's larger buffer.
		if d.sound, err = webrtc.NewTrackLocalStaticSample(sig.AudioCodec, "sound", "eris-direct-sound"); err == nil {
			_, err = pc.AddTrack(d.sound)
		}
		if err != nil {
			pc.Close()
			return "", err
		}
	}
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		topic := dc.Label() // eris-pad, eris-stats, eris-ping, eris-probe
		if topic == "eris-probe" {
			dc.OnOpen(func() {
				select {
				case d.probe <- dc:
				default:
				}
			})
			dc.OnMessage(func(m webrtc.DataChannelMessage) {
				select {
				case d.replies <- m.Data:
				default:
				}
			})
			return
		}
		dc.OnMessage(func(m webrtc.DataChannelMessage) {
			p.handle(who, topic, m.Data, func(b []byte) { _ = dc.Send(b) })
		})
	})
	// The one they have goes once the new one is up, and stays if it never
	// is: a player whose share is to come in another way doesn't miss a moment.
	var oldGone sync.Once
	replaced := func() {
		if old != nil {
			oldGone.Do(func() { p.dropDirect(old, "replaced") })
		}
	}
	if old != nil {
		time.AfterFunc(8*time.Second, func() {
			if pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
				p.dropDirect(d, "never came up")
			}
		})
	}
	var once sync.Once
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			defer func() { go replaced() }()
			route := "?"
			if pair, err := pcPair(pc); err == nil {
				route = pair
			}
			p.mu.Lock()
			resends := "no re-sends: a player"
			if d.viewer && *resendF {
				resends = "lost packets sent again: a viewer"
			} else if d.viewer {
				resends = "no re-sends (-resend=false)"
			}
			p.note("%s connected directly (%s; %s)", who, route, resends)
			// The first watcher of a peer-to-peer share: the line is tested
			// and the settings worked out before any picture goes to them.
			test := p.p2p && d.viewer && !p.locked && p.tester == ""
			if test {
				p.tester = who
			} else {
				d.open = true
				p.listDirect()
				if p.enc != nil {
					p.enc.RequestKeyframe()
				}
				p.replan(who + " started watching")
			}
			p.mu.Unlock()
			if test {
				go p.settle(d, route)
			} else if d.sound != nil {
				soundTo(d.sound, true)
			}
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed, webrtc.PeerConnectionStateDisconnected:
			once.Do(func() { p.dropDirect(d, strings.ToLower(st.String())) })
		}
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		pc.Close()
		return "", err
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		pc.Close()
		return "", err
	}
	gathered := addresses(pc)
	if err := pc.SetLocalDescription(ans); err != nil {
		pc.Close()
		return "", err
	}
	<-gathered
	p.mu.Lock()
	if p.direct == nil {
		p.direct = map[string]*lkDirect{}
	}
	p.direct[who] = d
	if old != nil && old.open {
		p.leaving = append(p.leaving, old)
		p.listDirect()
	}
	p.mu.Unlock()
	return pc.LocalDescription().SDP, nil
}

// addresses is closed once a connection has the addresses worth answering
// with: all of them, or a moment after the one the outside sees, or 1.5 s
// (as the app's side does: peer.svelte.js). An address server that can't be
// reached used to hold the answer for 5 s.
func addresses(pc *webrtc.PeerConnection) <-chan struct{} {
	done := make(chan struct{})
	var once sync.Once
	end := func() { once.Do(func() { close(done) }) }
	all := webrtc.GatheringCompletePromise(pc)
	go func() {
		select {
		case <-all:
		case <-time.After(1500 * time.Millisecond):
		}
		end()
	}()
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil && c.Typ == webrtc.ICECandidateTypeSrflx {
			time.AfterFunc(200*time.Millisecond, end)
		}
	})
	return done
}

// pcPair says which addresses the connection uses (for the diagnostics).
func pcPair(pc *webrtc.PeerConnection) (string, error) {
	sctp := pc.SCTP()
	if sctp == nil || sctp.Transport() == nil || sctp.Transport().ICETransport() == nil {
		return "", errors.New("no transport")
	}
	pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return "", errors.New("no pair")
	}
	return pair.Local.Typ.String() + " " + pair.Local.Address + " <-> " + pair.Remote.Typ.String() + " " + pair.Remote.Address, nil
}

// dropDirect ends a player's direct road (they go on through the call).
func (p *lkPub) dropDirect(d *lkDirect, why string) {
	if d.sound != nil {
		soundTo(d.sound, false)
	}
	p.mu.Lock()
	was := d.open
	d.open = false
	current := p.direct[d.who] == d
	if current {
		delete(p.direct, d.who)
	}
	p.leaving = slices.DeleteFunc(p.leaving, func(o *lkDirect) bool {
		if current && o != d && o.who == d.who { // the one they had goes on
			p.direct[d.who] = o
			return true
		}
		return o == d
	})
	p.listDirect()
	if p.p2p && (current || p.direct[d.who] == nil) {
		delete(p.reports, d.who) // their reports end with them
		delete(p.jb, d.who)
		if p.tester == d.who {
			p.tester = ""
		}
		viewers := false
		for _, o := range p.direct {
			viewers = viewers || o.viewer
		}
		if !viewers && p.locked {
			// Nobody watches: the next first watcher gets a fresh test.
			p.locked = false
			p.note("nobody watches: the next watcher's line is tested afresh")
		} else if was {
			p.replan(d.who + " stopped watching")
		}
	}
	if was {
		p.note("%s's direct connection ended (%s)", d.who, why)
		if d.lineKey != "" && d.lossN >= 20 { // (a report a second)
			if lost := d.lossSum / float64(d.lossN); lost > lineForget {
				lines.forget(d.lineKey)
				p.note("%.1f%% lost on average: their line is tested again next time", lost)
			} else {
				lines.keep(d.lineKey)
			}
		}
		if p.enc != nil {
			p.enc.RequestKeyframe()
		}
	}
	p.mu.Unlock()
	d.pc.Close()
}

// endDirect ends one watcher's connection (they stopped watching).
func (p *lkPub) endDirect(peer int64) {
	who := strconv.FormatInt(peer, 10)
	p.mu.Lock()
	ds := slices.DeleteFunc(slices.Clone(p.leaving), func(o *lkDirect) bool { return o.who != who })
	if d := p.direct[who]; d != nil {
		ds = append(ds, d)
	}
	p.mu.Unlock()
	for _, d := range ds {
		p.dropDirect(d, "stopped getting it from here")
	}
}

// dropAllDirect ends every direct road (the call ended).
func (p *lkPub) dropAllDirect() {
	p.mu.Lock()
	ds := make([]*lkDirect, 0, len(p.direct))
	for _, d := range p.direct {
		ds = append(ds, d)
	}
	ds = append(ds, p.leaving...)
	p.mu.Unlock()
	for _, d := range ds {
		p.dropDirect(d, "the stream stopped")
	}
}

// listDirect refreshes the open direct roads, for the frame loop. Call with
// p.mu held.
func (p *lkPub) listDirect() {
	p.directs = p.directs[:0]
	for _, d := range p.direct {
		if d.open {
			p.directs = append(p.directs, d)
		}
	}
	p.directs = append(p.directs, p.leaving...) // replaced once the new one is up
}

// keyframe asks the encoder for a keyframe.
func (p *lkPub) keyframe() {
	p.mu.Lock()
	if p.enc != nil {
		p.enc.RequestKeyframe()
	}
	p.mu.Unlock()
}

// sendFrame gives a frame to everyone connected straight (paced,
// directpace.go).
func (p *lkPub) sendFrame(s media.Sample) error {
	p.mu.Lock()
	ds := p.directs
	n := len(ds)
	list := append(make([]*lkDirect, 0, 8), ds...)
	if n > 0 && p.dpace == nil {
		p.dpace = newDirectPacer()
	}
	dp, kbps := p.dpace, directPaceKbps(p.planLine, p.kbps, n)
	if n > 0 && math.Abs(kbps-p.dpaceKbps) > 0.1*max(kbps, p.dpaceKbps) {
		if kbps > 0 {
			p.note("each frame paced at %.1f Mbps to the %d connected straight (the tested line)", kbps/1000, n)
		} else if p.dpaceKbps > 0 {
			p.note("frames no longer paced (no line test)")
		}
		p.dpaceKbps = kbps
	}
	p.mu.Unlock()
	if n > 0 {
		dp.send(s, list, kbps)
	}
	return nil
}

// pong is the answer to a player's ping.
func (p *lkPub) pong(who string, ping []byte) []byte {
	var in struct {
		T float64 `json:"t"`
	}
	if json.Unmarshal(ping, &in) != nil {
		return nil
	}
	p.mu.Lock()
	enc, f := p.encMs, p.fps
	pl := p.players[who]
	p.mu.Unlock()
	out := map[string]any{"t": in.T, "enc": float64(int(enc*10)) / 10, "fps": f}
	if pl != nil {
		// Their inputs' time here, arriving to the virtual controller (ms).
		pl.mu.Lock()
		med, p95, _ := pl.inputTimes()
		pl.mu.Unlock()
		out["in"], out["in95"] = med, p95
	}
	b, _ := json.Marshal(out)
	return b
}

// settle tests the first watcher's line, works out the stream's settings
// from it and both PCs (upfront.go), holds them, and then lets the picture
// go to the watcher, from an encoder already making it at those settings.
func (p *lkPub) settle(d *lkDirect, route string) {
	var line lineResult
	var lineErr error
	// A line tested before, between these same two connections, isn't tested
	// again: the picture goes at once (lines.go). Not while they watch other
	// shares: then the test says what's left beside those.
	key, alone := lineKey(d.pc), d.specs.Busy == 0
	known, seen := lines.get(key)
	if known = known && alone; known {
		line = lineResult{Kbps: seen.Kbps, Avg: seen.Kbps}
	} else {
		select {
		case dc := <-d.probe:
			line, lineErr = lineTest(dc, d.replies)
		case <-time.After(3 * time.Second):
			lineErr = errors.New("their app has no line test")
		}
		if lineErr == nil && alone {
			planned, _ := plannedLine(line)
			lines.put(key, planned)
		}
	}
	rtt := pairRTT(d.pc)

	p.mu.Lock()
	if p.direct[d.who] != d || !p.p2p {
		if p.tester == d.who {
			p.tester = ""
		}
		p.mu.Unlock()
		return
	}
	if alone {
		d.lineKey = key
	}
	in := upInputs{
		CapW: width, CapH: height, CapFPS: *fps,
		HWEnc: p.encName == "" || avenc.Hardware(p.encName),
		EncMs: p.encMs, EncH: p.encR.H,
		View: d.specs, MaxKbps: *maxKbps,
		FixH: p.fixH, FixKbps: p.fixKbps, FixFPS: p.fixFPS,
	}
	lossy := ""
	if lineErr == nil {
		in.LineKbps, lossy = plannedLine(line)
	}
	if d.sound != nil {
		in.SoundKbps = 128
	}
	p.planIn, p.planLine = in, in.LineKbps
	// Others who came while the line was tested share it already (they get
	// the picture as they connect: replan waits for this plan).
	shared := ""
	if n := 1 + p.openViewers(d); n > 1 && in.LineKbps > 0 {
		in.LineKbps /= float64(n)
		shared = fmt.Sprintf(", shared by %d watching", n)
	}
	c := upfront(in)
	p.lockH, p.lockKbps, p.lockFPS = c.Rung.H, c.Kbps, c.FPS
	p.locked, p.tester = true, ""
	p.applyLocked()
	lineNote := "no line test"
	if lineErr != nil {
		lineNote += " (" + lineErr.Error() + ")"
	} else if known {
		lineNote = fmt.Sprintf("line %.1f Mbps, as tested %s ago", line.Kbps/1000, time.Since(time.Unix(seen.Tested, 0)).Round(time.Minute))
	} else {
		lineNote = fmt.Sprintf("line %.1f Mbps (%.1f on average), %.1f%% of the test lost", line.Kbps/1000, line.Avg/1000, 100*line.Lost)
		if lossy != "" {
			lineNote += " (" + lossy + ")"
		}
	}
	p.note("worked out up front for %s (%s, round trip %.0f ms; %s%s): %s", d.who, route, rtt, lineNote, shared, strings.Join(c.Why, "; "))
	p.upfront = map[string]any{
		"for": d.who, "route": route, "rtt_ms": math.Round(rtt), "line": line, "line_error": errString(lineErr),
		"viewer": d.specs, "encoder": p.encName, "encode_ms": math.Round(p.encMs*10) / 10, "capture": fmt.Sprintf("%dx%d at %d fps", width, height, *fps),
		"picture": fmt.Sprintf("%dx%d at %d fps", p.rung.W, p.rung.H, p.fps), "kbps": p.kbps, "line_ms_a_frame": math.Round(c.LineMs*10) / 10,
		"why": c.Why,
	}
	want, wantF := p.rung, p.fps
	p.mu.Unlock()
	emit(stdioMsg{Type: "settled", Width: want.W, Height: want.H, FPS: wantF, Kbps: c.Kbps, Line: math.Round(line.Kbps)})

	// The picture goes to them once the encoder makes it at those settings.
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		p.mu.Lock()
		ready := p.enc != nil && p.encR == want && p.encF == wantF
		p.mu.Unlock()
		if ready {
			break
		}
	}
	p.mu.Lock()
	if p.direct[d.who] != d {
		p.mu.Unlock()
		return
	}
	d.open = true
	p.listDirect()
	if p.enc != nil {
		p.enc.RequestKeyframe()
	}
	p.replan(d.who + " started watching") // anyone who came meanwhile
	p.mu.Unlock()
	if d.sound != nil {
		soundTo(d.sound, true)
	}
}

// replan works a watch-only share's settings out again when someone starts
// or stops watching (DESIGN.md 16.2): the sharer's line, as tested with the
// first watcher, is shared by everyone watching now (one copy each), so the
// picture gets smaller as more watch and bigger again as they leave. Only
// then: nothing changes in between, nor before the first test. While someone
// plays it's the players who share the line (16.27), so only another player
// coming (never a bigger picture then) or going changes anything: quality
// gives way, never delay. One player alone keeps what they started with
// (15.7), also while the watchers are moved to those who pass it on. Settings
// set by hand stay as they are. Called with p.mu held.
func (p *lkPub) replan(why string) {
	if !p.p2p || !p.locked || p.tester != "" {
		return
	}
	n, before := 0, p.planPlayers
	for who := range p.players {
		if d := p.direct[who]; d != nil && d.viewer && d.open {
			n++
		}
	}
	p.planPlayers = n
	if len(p.players) == 0 {
		n = p.openViewers(nil)
	} else if n == before || before == 0 && n == 1 {
		return
	}
	if n == 0 {
		return
	}
	in := p.planIn
	line := p.planLine
	if line <= 0 && n > 1 {
		line = unknownLine // it couldn't be tested
	}
	in.LineKbps = line / float64(n)
	c := upfront(in)
	if c.Rung.H == p.lockH && c.Kbps == p.lockKbps && c.FPS == p.lockFPS {
		return
	}
	if p.planPlayers > before && c.Kbps > p.lockKbps {
		return
	}
	p.lockH, p.lockKbps, p.lockFPS = c.Rung.H, c.Kbps, c.FPS
	p.applyLocked()
	p.note("re-planned (%s, %d sharing it, %.1f Mbps of the line each): %s", why, n, in.LineKbps/1000, strings.Join(c.Why, "; "))
	emit(stdioMsg{Type: "settled", Width: p.rung.W, Height: p.rung.H, FPS: p.fps, Kbps: c.Kbps, Line: math.Round(p.planLine)})
}

// unknownLine: what a line that couldn't be tested is taken to carry when it's
// shared by several, kbps (one watcher gets the usual without a test).
const unknownLine = 16000

// openViewers counts the watchers getting the picture, besides but. Call
// with p.mu held.
func (p *lkPub) openViewers(but *lkDirect) int {
	n := 0
	for _, o := range p.direct {
		if o != but && o.viewer && o.open {
			n++
		}
	}
	return n
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
