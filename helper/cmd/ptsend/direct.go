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
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/freethought78/eris/helper/internal/portmap"
	"github.com/freethought78/eris/helper/internal/sig"
)

type lkDirect struct {
	who   string
	pc    *webrtc.PeerConnection
	video *webrtc.TrackLocalStaticSample
	sound *webrtc.TrackLocalStaticSample
	open  bool // connected (p.mu)
}

var (
	directMu   sync.Mutex
	directAPI  *webrtc.API
	directErr  error
	directFwd  *portmap.Forward
	directDone bool
)

// directSetup makes the direct road's WebRTC setup once: its port, forwarded
// on the router if it will, and the router's internet address offered.
func directSetup() (*webrtc.API, error) {
	directMu.Lock()
	defer directMu.Unlock()
	if directDone {
		return directAPI, directErr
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
	directAPI, _, directErr = sig.NewAPI(sig.Options{NetProfile: *netSim, UDPPort: port, PublicAddr: addr, Iface: *iface, CallCodec: true})
	return directAPI, directErr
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
func (p *lkPub) directOffer(peer int64, offer, stunURL string) (string, error) {
	api, err := directSetup()
	if err != nil {
		return "", err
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
	d := &lkDirect{who: who, pc: pc}
	if d.video, err = webrtc.NewTrackLocalStaticSample(sig.CallCodec, "video", "eris-direct"); err != nil {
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
		topic := dc.Label() // eris-pad, eris-stats, eris-ping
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
			d.open = true
			p.listDirect()
			p.note("%s connected directly (%s)", who, route)
			if p.enc != nil {
				p.enc.RequestKeyframe()
			}
			p.mu.Unlock()
			if d.sound != nil {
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
	p.mu.Unlock()
	for _, d := range list {
		_ = d.video.WriteSample(s)
	}
	if !callOn {
		return nil
	}
	return track.WriteSample(s, nil)
}

// pong is the answer to a player's ping.
func (p *lkPub) pong(ping []byte) []byte {
	var in struct {
		T float64 `json:"t"`
	}
	if json.Unmarshal(ping, &in) != nil {
		return nil
	}
	p.mu.Lock()
	enc, f := p.encMs, p.fps
	p.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"t": in.T, "enc": float64(int(enc*10)) / 10, "fps": f})
	return b
}
