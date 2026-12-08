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
	"strconv"
	"strings"
	"sync"
	"time"

	lksdk "github.com/livekit/server-sdk-go/v2"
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
	replies chan []byte              // ...and what they answer on it
}

var (
	directMu   sync.Mutex
	directAPI  *webrtc.API // players: never a re-send
	directView *webrtc.API // viewers of a share: lost packets sent again (sig.ViewerCodec)
	directErr  error
	directFwd  *portmap.Forward
	directDone bool
)

// directSetup makes the direct road's WebRTC setup once: its port, forwarded
// on the router if it will, and the router's internet address offered. It
// gives the players' API and the viewers' (both on that port).
func directSetup() (*webrtc.API, *webrtc.API, error) {
	directMu.Lock()
	defer directMu.Unlock()
	if directDone {
		return directAPI, directView, directErr
	}
	directDone = true
	port, addr := 0, ""
	if *udpPort > 0 {
		port = *udpPort + 1
	}
	if port > 0 && *useRouter {
		f, err := portmap.UDP(port, 4*time.Second)
		if err != nil {
			log.Printf("direct: the router didn't forward UDP %d (%v): only players on this network can connect straight", port, err)
		} else {
			directFwd = f
			addr = f.IP
			log.Printf("direct: the router (%s) forwards UDP %d; players reach %s", f.Kind, port, f.IP)
		}
	}
	if addr == "" && *public != "" {
		addr = *public // the app's idea of our address (it may need forwarding by hand)
	}
	directAPI, directView, _, directErr = sig.NewAPIs(sig.Options{NetProfile: *netSim, UDPPort: port, PublicAddr: addr, Iface: *iface, CallCodec: true})
	return directAPI, directView, directErr
}

// directClose takes the router's forward down (the helper is ending).
func directClose() {
	directMu.Lock()
	defer directMu.Unlock()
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
	// Peer to peer: anyone the app sends (it checks they're in our call);
	// through the call, only players.
	allowed := p.p2p || (p.players[who] != nil && p.room != nil)
	old := p.direct[who]
	p.mu.Unlock()
	if !allowed {
		return "", errors.New("not streaming to them")
	}
	if old != nil {
		p.dropDirect(old, "replaced")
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
			p.handle(who, topic, m.Data, false, func(b []byte) { _ = dc.Send(b) })
		})
	})
	var once sync.Once
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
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
	gathered := webrtc.GatheringCompletePromise(pc)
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
	p.mu.Unlock()
	return pc.LocalDescription().SDP, nil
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
	if p.direct[d.who] == d {
		delete(p.direct, d.who)
	}
	p.listDirect()
	if p.p2p {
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
		p.callAt = time.Now() // the call's copy straight back, for them
		if p.enc != nil {
			p.enc.RequestKeyframe()
		}
	}
	p.mu.Unlock()
	d.pc.Close()
}

// endDirect ends one watcher's connection (they stopped watching).
func (p *lkPub) endDirect(peer int64) {
	p.mu.Lock()
	d := p.direct[strconv.FormatInt(peer, 10)]
	p.mu.Unlock()
	if d != nil {
		p.dropDirect(d, "stopped watching")
	}
}

// dropAllDirect ends every direct road (the call ended).
func (p *lkPub) dropAllDirect() {
	p.mu.Lock()
	ds := make([]*lkDirect, 0, len(p.direct))
	for _, d := range p.direct {
		ds = append(ds, d)
	}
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
}

// keyframe asks the encoder for a keyframe.
func (p *lkPub) keyframe() {
	p.mu.Lock()
	if p.enc != nil {
		p.enc.RequestKeyframe()
	}
	p.mu.Unlock()
}

// sendFrame gives a frame to every direct player first (they're waiting on
// it), then to the call, unless nobody watches there (see the top).
func (p *lkPub) sendFrame(track *lksdk.LocalTrack, s media.Sample) error {
	p.mu.Lock()
	ds := p.directs
	n := len(ds)
	callOn := track != nil && (n == 0 || time.Since(p.callAt) < 5*time.Second)
	if callOn && !p.callOn {
		p.callOn = true
		if p.enc != nil && n > 0 {
			p.enc.RequestKeyframe() // back to the call: a whole picture first
		}
		if n > 0 {
			p.note("frames to the call again (someone watches there)")
		}
	} else if !callOn && p.callOn && track != nil {
		p.callOn = false
		p.note("frames only to the direct players (nobody watches through the call)")
	}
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
	if !callOn {
		return nil
	}
	return track.WriteSample(s, nil)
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
	select {
	case dc := <-d.probe:
		line, lineErr = lineTest(dc, d.replies)
	case <-time.After(3 * time.Second):
		lineErr = errors.New("their app has no line test")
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
// then: nothing changes in between. Never while someone plays (Play
// Together is tested once and held, 15.7), nor before the first test.
// Settings set by hand stay as they are. Called with p.mu held.
func (p *lkPub) replan(why string) {
	if !p.p2p || !p.locked || p.tester != "" || len(p.players) > 0 || p.planLine <= 0 {
		return
	}
	n := p.openViewers(nil)
	if n == 0 {
		return
	}
	in := p.planIn
	in.LineKbps = p.planLine / float64(n)
	c := upfront(in)
	if c.Rung.H == p.lockH && c.Kbps == p.lockKbps && c.FPS == p.lockFPS {
		return
	}
	p.lockH, p.lockKbps, p.lockFPS = c.Rung.H, c.Kbps, c.FPS
	p.applyLocked()
	p.note("re-planned (%s, %d watching, %.1f Mbps of the line each): %s", why, n, in.LineKbps/1000, strings.Join(c.Why, "; "))
	emit(stdioMsg{Type: "settled", Width: p.rung.W, Height: p.rung.H, FPS: p.fps, Kbps: c.Kbps, Line: math.Round(p.planLine)})
}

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
