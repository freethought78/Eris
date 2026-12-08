package main

// Publishing into the call (LiveKit): the stream everyone in the call sees,
// encoded here on the graphics card at full frame rate, instead of the app's
// own screen capture (encoded by Chromium, in software, at about 15 fps).
//
// The helper joins the call as its own participant, "<member>~live" (the
// server's token says so), and publishes one video track, "game" (Go Live) or "screen" (a shared
// screen). The app
// publishes the sound next to it, as it always has. Players the host has let
// in send their controller over the call's data channel ("eris-pad", the same
// packets as the direct path), and every watcher reports how the picture
// arrives ("eris-stats"), which sets the bitrate and picture size: one
// picture for all, so the slowest watcher sets it.
//
// The app drives it over stdio: "livekit" (url, token, fingerprint) joins a
// call, "livekit-off" leaves it, "allow" lets a player's controller in, and
// "end" takes it back. "quality" sets the picture size, bitrate and frame
// rate by hand, each one or all left automatic (Dev Notes #175); every
// change goes into the summary for the server's diagnostics. A player's
// app pings ("eris-ping") and we answer at once ("eris-pong") with how long
// encoding takes, so it can show how long its own input takes to come back
// on its screen (Dev Notes #176).

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/freethought78/eris/helper/internal/avenc"
	"github.com/freethought78/eris/helper/internal/mono"
	"github.com/freethought78/eris/helper/internal/pad"
)

// lkRung is a picture size for the call's stream; all at the capture rate.
type lkRung struct{ W, H int }

// lkMinBPP is the fewest bits per pixel a picture size needs to look clean:
// under it, a smaller picture at the same bitrate looks better (as package
// ladder does for players).
const (
	lkMinBPP  = 0.04
	lkUpBPP   = 0.05 // ...and a size is only gone back up to with room to spare
	lkMinKbps = 1500
)

// lkStats is a watcher's report, about once a second.
type lkStats struct {
	Lost   float64 `json:"lost"`   // % of packets lost since the last report
	FPS    float64 `json:"fps"`    // frames shown per second
	Kbps   float64 `json:"kbps"`   // video arriving
	JB     float64 `json:"jb"`     // ms frames wait in the jitter buffer
	RT     float64 `json:"rt"`     // a player's input back on their screen, ms (an estimate)
	Freeze int     `json:"freeze"` // pictures that froze since the last report
	Player bool    `json:"player"` // they're playing, not just watching
	at     time.Time
}

type lkPlayer struct {
	mu      sync.Mutex // its own: input never waits on the stream's lock (Dev Notes #190)
	pad     virtualPad
	lastSeq uint32
	inputs  int
	since   time.Time
	// How long each input took here, from its message arriving to the
	// virtual controller having it (microseconds), the last 512.
	took  [512]int32
	nTook int
	maxUs int32
}

// inputTimes: the player's inputs' time here, from arriving to the virtual
// controller (ms): the median, the 95th percentile and the slowest.
func (pl *lkPlayer) inputTimes() (med, p95, max float64) {
	n := min(pl.nTook, len(pl.took))
	if n == 0 {
		return 0, 0, 0
	}
	v := append([]int32(nil), pl.took[:n]...)
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	ms := func(us int32) float64 { return math.Round(float64(us)/10) / 100 }
	return ms(v[n/2]), ms(v[min(n-1, n*95/100)]), ms(pl.maxUs)
}

type lkPub struct {
	// A shared window that stops drawing (Windows can't capture some
	// minimised windows and fullscreen games on their own): the sharer is
	// told, and offered the whole screen (the app; never switched by
	// itself, which could show more than they meant to share).
	lastFrameAt time.Time
	stalled     bool
	ops         sync.Mutex // one join or leave at a time
	sound       *lkSound   // the game's sound, published by us (Windows)
	mu          sync.Mutex
	room        *lksdk.Room
	track       *lksdk.LocalTrack
	cancel      context.CancelFunc
	enc         *avenc.Encoder
	kbps        int
	maxKbps     int
	rung        lkRung
	rungs       []lkRung
	fps         int
	lastCut     time.Time
	lastUp      time.Time
	calm        time.Time // since when no watcher has had trouble
	reports     map[string]lkStats
	players     map[string]*lkPlayer // member id -> their controller
	changes     []string
	started     time.Time
	frames      int64
	bytes       int64

	// Steady jitter isn't congestion: each watcher's usual smoothing wait,
	// so only a wait that grows counts as trouble (a tester whose connection
	// always waited ~94 ms got 46 needless cuts in 12 minutes).
	jb   map[string][]float64
	jbAt map[string]time.Time // the report last counted, per watcher
	// What the encoder really keeps up with: frames made over the last few
	// seconds; a picture size it can't make at full rate is stepped back
	// from and not tried again for a while (a PC whose encoder made ~48 fps
	// at 900p flipped between 720p and 900p every half minute).
	fpsWin   []lkFrames
	encFPS   float64
	prevRung lkRung
	stepUpAt time.Time
	capH     int
	capUntil time.Time
	slowFrom time.Time

	// Set by hand (0: automatic), from the app's "quality".
	fixH, fixKbps, fixFPS int
	direct                map[string]*lkDirect // players on the direct road (direct.go)
	directs               []*lkDirect          // ...those connected, for the frame loop
	callAt                time.Time            // last sign someone watches through the call
	callOn                bool                 // frames go to the call
	encName               string               // the encoder in use
	p2p                   bool                 // streaming with no call: straight to each watcher
	troubleAt             time.Time            // last trouble noted while the bitrate is set by hand
	slowNoted             time.Time
	encMs                 float64 // encoding a frame, ms (smoothed)

	// Worked out up front for a peer-to-peer share (upfront.go), then held:
	// nothing changes them mid-stream.
	lockH, lockKbps, lockFPS int
	locked                   bool   // held for those watching now
	tester                   string // the watcher whose line is being tested
	upfront                  map[string]any
	planIn                   upInputs     // what the settings were worked out from, for re-planning (DESIGN.md 16.2)
	planLine                 float64      // the tested line, kbps (0: no test)
	dpace                    *directPacer // frames to the direct connections, paced (directpace.go)
	dpaceKbps                float64      // its rate last noted
	encR                     lkRung       // what the running encoder makes
	encF                     int
}

type lkFrames struct {
	at     time.Time
	frames int64
}

var lk = &lkPub{players: map[string]*lkPlayer{}, reports: map[string]lkStats{}}

// lkSound is the game's sound as a track of the call (Windows: Windows
// itself leaves Eris out; Chromium's own way didn't, Dev Notes #71).
type lkSound struct{ t *lksdk.LocalTrack }

func (s lkSound) WriteSample(m media.Sample) error { return s.t.WriteSample(m, nil) }

// lkRungs: the captured size (up to 1440 lines), then 1080p, 900p and 720p.
func lkRungs() []lkRung {
	var rs []lkRung
	add := func(h int) {
		if h > height {
			return
		}
		w := (width*h/height + 1) &^ 1
		if len(rs) > 0 && rs[len(rs)-1].H == h {
			return
		}
		rs = append(rs, lkRung{w, h})
	}
	add(min(height, 1440))
	for _, h := range []int{1080, 900, 720} {
		add(h)
	}
	if len(rs) == 0 {
		rs = []lkRung{{width &^ 1, height &^ 1}}
	}
	return rs
}

// lkRungFor is a picture h lines high, the captured shape (at most the
// captured size).
func lkRungFor(h int) lkRung {
	if h <= 0 || h >= height {
		return lkRung{width &^ 1, height &^ 1}
	}
	return lkRung{(width*h/height + 1) &^ 1, h &^ 1}
}

// fpsChoices: the frame rates to pick from, best first. Automatic is the
// capture rate, and 30 when even the smallest picture at full rate would
// look blocky at this bitrate.
func (p *lkPub) fpsChoices() []int {
	if p.fixFPS > 0 {
		return []int{p.fixFPS}
	}
	if p.lockFPS > 0 {
		return []int{p.lockFPS}
	}
	if *fps > 30 {
		return []int{*fps, 30}
	}
	return []int{*fps}
}

func (p *lkPub) rungChoices() []lkRung {
	if p.fixH > 0 {
		return []lkRung{lkRungFor(p.fixH)}
	}
	if p.lockH > 0 {
		return []lkRung{lkRungFor(p.lockH)}
	}
	return p.rungs
}

// pick is the largest picture, at the highest frame rate, that the bitrate
// makes look clean (whatever is set by hand stays as it is).
func (p *lkPub) pick(kbps int, up bool) (lkRung, int) {
	need := lkMinBPP
	if up {
		need = lkUpBPP
	}
	rs, fs := p.rungChoices(), p.fpsChoices()
	for _, f := range fs {
		for _, r := range rs {
			if p.fixH == 0 && p.capH > 0 && r.H > p.capH && time.Now().Before(p.capUntil) {
				continue // the encoder couldn't keep up at this size lately
			}
			if float64(kbps)*1000/float64(r.W*r.H*f) >= need {
				return r, f
			}
		}
	}
	return rs[len(rs)-1], fs[len(fs)-1]
}

// settings says what's set by hand and what's automatic.
func (p *lkPub) settings() string {
	auto := func(v int, unit string) string {
		if v == 0 {
			return "auto"
		}
		return fmt.Sprintf("%d%s (by hand)", v, unit)
	}
	return fmt.Sprintf("resolution %s, bitrate %s, frame rate %s", auto(p.fixH, "p"), auto(p.fixKbps, " kbps"), auto(p.fixFPS, " fps"))
}

// setQuality takes the app's settings: 0 is automatic.
func (p *lkPub) setQuality(h, kbps, f int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if h < 0 || kbps < 0 || f < 0 || (p.fixH == h && p.fixKbps == kbps && p.fixFPS == f) {
		return
	}
	p.fixH, p.fixKbps, p.fixFPS = h, min(kbps, 100000), min(f, 240)
	if p.room == nil && !p.p2p {
		return // used when the stream starts
	}
	p.applyLocked()
	p.note("settings: %s; now %dx%d at %d fps, %.1f Mbps", p.settings(), p.rung.W, p.rung.H, p.fps, float64(p.kbps)/1000)
}

// applyLocked puts the settings into effect. Call with p.mu held.
func (p *lkPub) applyLocked() {
	if p.fixKbps > 0 {
		p.kbps = p.fixKbps
	} else if p.lockKbps > 0 {
		p.kbps = p.lockKbps
	} else {
		p.kbps = min(p.kbps, p.maxKbps)
	}
	if p.enc != nil {
		p.enc.SetKbps(p.kbps)
	}
	p.capH = 0 // a new choice: every size may be tried again
	p.rung, p.fps = p.pick(p.kbps, false)
}

// pinTLS makes the LiveKit signalling trust only the server's own
// certificate (its fingerprint, as in the join link), as the app does.
func pinTLS(fp string) {
	if fp == "" {
		return
	}
	d := *websocket.DefaultDialer
	d.TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, // checked below, against the pin
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no certificate")
			}
			sum := sha256.Sum256(raw[0])
			if base64.RawURLEncoding.EncodeToString(sum[:]) != fp {
				return errors.New("the server's certificate doesn't match its fingerprint")
			}
			return nil
		},
	}
	websocket.DefaultDialer = &d
}

// join connects to a call and starts publishing (replacing an earlier call).
func (p *lkPub) join(url, token, fp, name string) {
	if name != "screen" {
		name = "game"
	}
	p.ops.Lock()
	defer p.ops.Unlock()
	p.leaveLocked()
	pinTLS(fp)
	cb := lksdk.NewRoomCallback()
	cb.ParticipantCallback.OnDataPacket = p.data
	cb.OnParticipantDisconnected = func(rp *lksdk.RemoteParticipant) {
		p.mu.Lock()
		delete(p.reports, rp.Identity())
		delete(p.jb, rp.Identity())
		p.mu.Unlock()
	}
	room, err := lksdk.ConnectToRoomWithToken(url, token, cb, lksdk.WithAutoSubscribe(false))
	if err != nil {
		log.Printf("call: couldn't join: %v", err)
		emit(stdioMsg{Type: "livekit-error", Error: err.Error()})
		return
	}
	track, err := lksdk.NewLocalTrack(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
		SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
	}, lksdk.WithRTCPHandler(func(pkt rtcp.Packet) {
		switch pkt.(type) {
		case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
			p.mu.Lock()
			p.callAt = time.Now() // someone watches through the call
			if p.enc != nil {
				p.enc.RequestKeyframe() // someone new is watching, or lost the picture
			}
			p.mu.Unlock()
		}
	}))
	if err != nil {
		room.Disconnect()
		emit(stdioMsg{Type: "livekit-error", Error: err.Error()})
		return
	}
	p.mu.Lock()
	p.resetLocked()
	p.callAt, p.callOn = time.Now(), true
	p.mu.Unlock()
	if _, err := room.LocalParticipant.PublishTrack(track, &lksdk.TrackPublicationOptions{
		Name: name, Source: livekit.TrackSource_SCREEN_SHARE, VideoWidth: p.rung.W, VideoHeight: p.rung.H,
	}); err != nil {
		room.Disconnect()
		emit(stdioMsg{Type: "livekit-error", Error: err.Error()})
		return
	}
	// On Windows the sound goes from here too, when Windows' capture
	// without Eris works; otherwise the app sends its own (see voice.svelte.js).
	soundFrom := "app"
	for i := 0; i < 30 && *gameSound && soundNote() == ""; i++ {
		time.Sleep(100 * time.Millisecond) // the sound may still be starting
	}
	if runtime.GOOS == "windows" && soundNote() == "on" {
		st, err := lksdk.NewLocalTrack(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2})
		if err == nil {
			_, err = room.LocalParticipant.PublishTrack(st, &lksdk.TrackPublicationOptions{
				Name: "game-sound", Source: livekit.TrackSource_SCREEN_SHARE_AUDIO, Stereo: true, DisableDTX: true,
			})
		}
		if err != nil {
			log.Printf("call: the game's sound couldn't go to the call: %v", err)
		} else {
			p.sound = &lkSound{st}
			soundTo(p.sound, true)
			soundFrom = "helper"
			log.Printf("call: the game's sound goes from here (Eris left out by Windows)")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.room, p.track, p.cancel = room, track, cancel
	p.mu.Unlock()
	log.Printf("call: publishing %dx%d at %d fps, %d kbps, to %s", p.rung.W, p.rung.H, p.fps, p.kbps, room.Name())
	emit(stdioMsg{Type: "livekit-on", Width: p.rung.W, Height: p.rung.H, FPS: p.fps, Sound: soundFrom})
	go p.stream(ctx)
	go p.control(ctx)
	go directSetup() // the router's forward, ready before a player asks
}

// resetLocked starts a stream's state afresh. Call with p.mu held.
func (p *lkPub) resetLocked() {
	p.rungs = lkRungs()
	p.fps = *fps
	p.maxKbps = *kbps
	if *maxKbps > 0 {
		p.maxKbps = *maxKbps
	}
	p.kbps = min(p.maxKbps, 8000)
	p.started = time.Now()
	p.changes = nil
	p.frames, p.bytes = 0, 0
	p.jb, p.jbAt, p.fpsWin, p.encFPS, p.capH, p.stepUpAt, p.slowFrom = nil, nil, nil, 0, 0, time.Time{}, time.Time{}
	p.calm = time.Now()
	p.encMs = 0
	p.encName = ""
	p.p2p = false
	p.lockH, p.lockKbps, p.lockFPS, p.locked, p.tester, p.upfront = 0, 0, 0, false, "", nil
	p.applyLocked()
	p.note("settings: %s", p.settings())
}

// startP2P streams with no call at all (DESIGN.md 15.6): every watcher and
// player connects straight to us (direct.go) and gets the same frames and
// the game's sound; the call's server only introduces them.
func (p *lkPub) startP2P(name string) {
	p.ops.Lock()
	defer p.ops.Unlock()
	p.leaveLocked()
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.resetLocked()
	p.p2p = true
	p.callOn = false
	p.cancel = cancel
	p.note("streaming %s peer to peer: no call", name)
	w, h, f, k := p.rung.W, p.rung.H, p.fps, p.kbps
	p.mu.Unlock()
	log.Printf("p2p: streaming %s, %dx%d at %d fps, %d kbps, straight to each watcher", name, w, h, f, k)
	emit(stdioMsg{Type: "p2p-on", Width: w, Height: h, FPS: f})
	go p.stream(ctx)
	go p.control(ctx)
	go directSetup() // the router's forward, ready before anyone watches
}

// leave stops publishing and leaves the call; players' controllers unplug.
func (p *lkPub) leave() {
	p.ops.Lock()
	defer p.ops.Unlock()
	p.leaveLocked()
}

func (p *lkPub) leaveLocked() {
	if p.sound != nil {
		soundTo(p.sound, false)
		p.sound = nil
	}
	p.mu.Lock()
	room, cancel, wasP2P := p.room, p.cancel, p.p2p
	p.room, p.track, p.cancel = nil, nil, nil
	players := p.players
	p.players = map[string]*lkPlayer{}
	p.reports = map[string]lkStats{}
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	for id, pl := range players {
		p.endPlayer(id, pl)
	}
	p.dropAllDirect()
	if room != nil {
		room.Disconnect()
	}
	if room != nil || wasP2P {
		emit(stdioMsg{Type: "summary", Summary: p.summary()})
		log.Printf("call: stopped publishing")
	}
	p.mu.Lock()
	p.p2p = false
	p.mu.Unlock()
}

func (p *lkPub) summary() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	secs := time.Since(p.started).Seconds()
	return map[string]any{
		"mode": map[bool]string{true: "p2p", false: "call"}[p.p2p], "seconds": secs, "fps": float64(p.frames) / max(secs, 1),
		"video_mbps":    float64(p.bytes) * 8 / max(secs, 1) / 1e6,
		"final_picture": fmt.Sprintf("%dx%d at %d fps", p.rung.W, p.rung.H, p.fps), "final_rate_kbps": p.kbps,
		"settings": p.settings(), "encode_ms": math.Round(p.encMs*10) / 10, "encoder": p.encName,
		"changes": p.changes, "upfront": p.upfront,
	}
}

// allow lets a member's controller in (the host said yes).
func (p *lkPub) allow(peer int64) {
	id := strconv.FormatInt(peer, 10)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.players[id]; !ok {
		p.players[id] = &lkPlayer{since: time.Now()}
		log.Printf("call: player %s may use a controller", id)
	}
}

// endAll takes every player's controller back (controllers off).
func (p *lkPub) endAll() {
	p.mu.Lock()
	players := p.players
	p.players = map[string]*lkPlayer{}
	p.mu.Unlock()
	for id, pl := range players {
		p.endPlayer(id, pl)
	}
	p.dropAllDirect()
}

// end takes a member's controller back.
func (p *lkPub) end(peer int64) {
	id := strconv.FormatInt(peer, 10)
	p.mu.Lock()
	pl := p.players[id]
	delete(p.players, id)
	d := p.direct[id]
	p.mu.Unlock()
	if pl != nil {
		p.endPlayer(id, pl)
	}
	if d != nil {
		p.dropDirect(d, "controller taken back")
	}
}

func (p *lkPub) endPlayer(id string, pl *lkPlayer) {
	pl.mu.Lock()
	defer pl.mu.Unlock()
	if pl.pad != nil {
		pl.pad.Close()
		pl.pad = nil
	}
	peer, _ := strconv.ParseInt(id, 10, 64)
	med, p95, mx := pl.inputTimes()
	log.Printf("call: player %s's controller unplugged (%d inputs; each took %.2f ms here, 95%% within %.2f, the slowest %.2f)", id, pl.inputs, med, p95, mx)
	emit(stdioMsg{Type: "summary", Peer: peer, Summary: map[string]any{
		"mode": "call", "seconds": time.Since(pl.since).Seconds(), "inputs": pl.inputs,
		// From an input arriving to the virtual controller having it (ms).
		"input_here_ms": []float64{med, p95, mx},
	}})
}

// data takes controllers, watchers' reports and pings from the call.
func (p *lkPub) data(d lksdk.DataPacket, params lksdk.DataReceiveParams) {
	u, ok := d.(*lksdk.UserDataPacket)
	if !ok {
		return
	}
	who := params.SenderIdentity
	p.handle(who, u.Topic, u.Payload, true, func(b []byte) {
		p.mu.Lock()
		room := p.room
		p.mu.Unlock()
		if room != nil {
			go room.LocalParticipant.PublishDataPacket(lksdk.UserData(b), lksdk.WithDataPublishTopic("eris-pong"),
				lksdk.WithDataPublishDestination([]string{who}), lksdk.WithDataPublishReliable(false))
		}
	})
}

// handle takes one message from a watcher or player, by the call
// (fromCall) or the direct road; reply answers a ping the same way.
func (p *lkPub) handle(who, topic string, payload []byte, fromCall bool, reply func([]byte)) {
	switch topic {
	case "eris-pad":
		t0 := time.Now()
		st, err := pad.Unmarshal(payload)
		if err != nil {
			return
		}
		p.mu.Lock()
		pl := p.players[who]
		p.mu.Unlock()
		if pl == nil || !padsOn.Load() {
			return // not let in (or taken back)
		}
		// The player's own lock only: the encoder and the once-a-second
		// look at the watchers never hold an input up.
		pl.mu.Lock()
		defer pl.mu.Unlock()
		if st.Seq <= pl.lastSeq && pl.lastSeq-st.Seq < 1<<31 {
			return // older than what we already applied (or a copy of it)
		}
		pl.lastSeq = st.Seq
		pl.inputs++
		if pl.pad == nil {
			v, err := newPad("Eris Pad")
			if err != nil {
				log.Printf("virtual controller: %v", err)
				msg := "The player's controller can't work: " + err.Error()
				if errors.Is(err, errNoPadDriver) {
					msg = "no-pad-driver"
				}
				emit(stdioMsg{Type: "notice", Error: msg})
				padsOn.Store(false)
				return
			}
			pl.pad = v
			log.Printf("call: virtual controller plugged in for player %s", who)
			t0 = time.Now() // plugging in is once; time the inputs themselves
		}
		if err := pl.pad.Apply(st); err != nil {
			log.Printf("virtual controller: %v", err)
		}
		us := int32(min(time.Since(t0).Microseconds(), 1<<30))
		pl.took[pl.nTook%len(pl.took)] = us
		pl.nTook++
		pl.maxUs = max(pl.maxUs, us)
	case "eris-ping": // a player measuring their round trip: answer at once
		if b := p.pong(who, payload); b != nil {
			reply(b)
		}
	case "eris-stats":
		var s lkStats
		if json.Unmarshal(payload, &s) != nil {
			return
		}
		s.at = time.Now()
		p.mu.Lock()
		if fromCall {
			p.callAt = s.at // someone watches through the call
		}
		if _, was := p.reports[who]; !was {
			watcher(who, true)
		}
		p.reports[who] = s
		p.mu.Unlock()
	}
}

// stream captures, encodes and publishes until the call ends; a new picture
// size needs a new encoder.
func (p *lkPub) stream(ctx context.Context) {
	for ctx.Err() == nil {
		p.mu.Lock()
		r, kbps, fps, track, p2p := p.rung, p.kbps, p.fps, p.track, p.p2p
		p.mu.Unlock()
		if track == nil && !p2p {
			return
		}
		enc, err := avenc.New(*display, width, height, offX, offY, r.W, r.H, fps, kbps, *encoder)
		if err != nil && avenc.Window != 0 && p.windowResized() {
			continue // a shared window changed size: capture it at its new one
		}
		if err != nil {
			log.Printf("call: %v", err)
			if avenc.Window != 0 {
				emit(stdioMsg{Type: "window-failed", Error: err.Error()})
			}
			emit(stdioMsg{Type: "livekit-error", Error: err.Error()})
			return
		}
		if enc.Name == "libx264" && r.H > 1080 {
			// Encoding on the processor: at most 1080p, so it keeps up.
			enc.Close()
			p.mu.Lock()
			var rs []lkRung
			for _, x := range p.rungs {
				if x.H <= 1080 {
					rs = append(rs, x)
				}
			}
			if len(rs) > 0 {
				p.rungs = rs
			}
			if p.lockH > 1080 {
				p.lockH = 1080 // held, but not past what the processor keeps up with
			}
			p.rung, p.fps = p.pick(p.kbps, false)
			p.mu.Unlock()
			log.Printf("call: encoding on the processor: at most 1080p")
			continue
		}
		p.mu.Lock()
		p.enc = enc
		p.encR, p.encF = r, fps
		if p.lastFrameAt.IsZero() {
			p.lastFrameAt = time.Now()
		}
		if enc.Name != p.encName {
			p.encName = enc.Name
			where := "the graphics card"
			if !avenc.Hardware(enc.Name) {
				where = "the processor"
			}
			p.note("encoder: %s (%s)", enc.Name, where)
			emit(stdioMsg{Type: "encoder", Name: enc.Name, On: avenc.Hardware(enc.Name)})
		}
		p.mu.Unlock()
		log.Printf("call: encoding %dx%d at %d fps with %s", r.W, r.H, fps, enc.Name)
		frame := time.Second / time.Duration(fps)
		last := mono.Now()
		for ctx.Err() == nil {
			p.mu.Lock()
			changed := p.rung != r || p.fps != fps
			p.mu.Unlock()
			if changed {
				break
			}
			if err := enc.Grab(); err != nil {
				log.Printf("call: %v", err)
				break
			}
			t0 := mono.Now()
			au, _, err := enc.Encode()
			if err != nil {
				log.Printf("call: %v", err)
				break
			}
			if au == nil {
				continue
			}
			now := mono.Now()
			ms := float64(now-t0) / 1e6
			d := time.Duration(now - last)
			last = now
			if d <= 0 || d > time.Second {
				d = frame
			}
			if err := p.sendFrame(track, media.Sample{Data: au, Duration: d}); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("call: send: %v", err)
			}
			p.mu.Lock()
			p.frames++
			p.lastFrameAt = time.Now()
			p.bytes += int64(len(au))
			if p.encMs == 0 {
				p.encMs = ms
			} else {
				p.encMs += (ms - p.encMs) / 30
			}
			p.mu.Unlock()
		}
		p.mu.Lock()
		p.enc, p.encF = nil, 0
		p.mu.Unlock()
		enc.Close()
	}
}

// control sets the bitrate from watchers' reports, once a second: down
// quickly when anyone's picture suffers, up slowly when nobody's has for a
// while; the picture size follows the bitrate.
func (p *lkPub) control(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	logT := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		p.mu.Lock()
		// The frame rate the encoder really makes, over the last 3 seconds.
		p.fpsWin = append(p.fpsWin, lkFrames{now, p.frames})
		for len(p.fpsWin) > 1 && now.Sub(p.fpsWin[0].at) > 3*time.Second {
			p.fpsWin = p.fpsWin[1:]
		}
		if first := p.fpsWin[0]; now.Sub(first.at) >= 2*time.Second {
			p.encFPS = float64(p.frames-first.frames) / now.Sub(first.at).Seconds()
		}
		if avenc.Window != 0 && !p.lastFrameAt.IsZero() && len(p.reports) > 0 {
			quiet := now.Sub(p.lastFrameAt)
			if quiet > windowStall && !p.stalled {
				p.stalled = true
				p.note("the shared window hasn't drawn for %.0f s", quiet.Seconds())
				emit(stdioMsg{Type: "window-stalled"})
			} else if quiet < 2*time.Second && p.stalled {
				p.stalled = false
				p.note("the shared window draws again")
				emit(stdioMsg{Type: "window-drawing"})
			}
		}
		made := float64(p.fps)
		if p.encFPS > 0 {
			made = min(made, p.encFPS)
		}
		if p.jb == nil {
			p.jb, p.jbAt = map[string][]float64{}, map[string]time.Time{}
		}
		var worst string
		trouble := false
		for who, s := range p.reports {
			if now.Sub(s.at) > 6*time.Second { // stopped watching (or gone quiet)
				delete(p.reports, who)
				watcher(who, false)
				continue
			}
			if now.Sub(s.at) > 3*time.Second {
				continue
			}
			usual := median(p.jb[who])
			if !s.at.Equal(p.jbAt[who]) { // each report counted once
				p.jbAt[who] = s.at
				p.jb[who] = append(p.jb[who], s.JB)
				if len(p.jb[who]) > 30 {
					p.jb[who] = p.jb[who][1:]
				}
			}
			bad := ""
			switch {
			case s.Lost > 3:
				bad = fmt.Sprintf("%s loses %.0f%% of packets", who, s.Lost)
			case s.Freeze > 0:
				bad = fmt.Sprintf("%s's picture froze", who)
			case s.JB > 120 && (len(p.jb[who]) < 10 || s.JB > 1.5*usual+20):
				// Only a wait that's growing: a steady one is the connection's
				// jitter, which a lower bitrate doesn't cure.
				bad = fmt.Sprintf("%s's picture waits %.0f ms to smooth out arrival (usually %.0f)", who, s.JB, usual)
			case s.FPS > 0 && s.FPS < 0.7*made && s.Kbps < 0.8*float64(p.kbps):
				// Against what the encoder makes, not the target: a slow
				// encoder isn't a slow connection.
				bad = fmt.Sprintf("%s shows only %.0f fps, %.1f Mbps arriving", who, s.FPS, s.Kbps/1000)
			}
			if bad != "" {
				trouble, worst = true, bad
			}
		}
		before, rung := p.kbps, p.rung
		// A picture size the encoder can't make at full rate: back to the
		// last one, and that size isn't tried again for 3 minutes.
		slow := p.encFPS > 0 && p.encFPS < 0.85*float64(p.fps)
		if !slow {
			p.slowFrom = time.Time{}
		} else if p.slowFrom.IsZero() {
			p.slowFrom = now
		}
		hold := p.p2p // peer to peer: set up front, then held (upfront.go)
		if slow && (p.fixH > 0 || hold) {
			if now.Sub(p.slowFrom) >= 6*time.Second && now.Sub(p.slowNoted) >= 30*time.Second {
				p.slowNoted = now
				p.note("the encoder makes only %.0f of %d fps at %dx%d (%s)", p.encFPS, p.fps, rung.W, rung.H, map[bool]string{true: "held for the stream", false: "set by hand"}[hold && p.fixH == 0])
			}
		} else if slow && now.Sub(p.stepUpAt) < 8*time.Second && now.Sub(p.stepUpAt) >= 3*time.Second && p.prevRung.H > 0 && p.prevRung.H < rung.H {
			p.capH, p.capUntil = p.prevRung.H, now.Add(3*time.Minute)
			p.rung = p.prevRung
			p.note("picture %dx%d -> %dx%d: the encoder makes only %.0f fps at the bigger size", rung.W, rung.H, p.rung.W, p.rung.H, p.encFPS)
			rung = p.rung
			p.stepUpAt = time.Time{}
		} else if slow && now.Sub(p.slowFrom) >= 6*time.Second && rung.H > p.rungs[len(p.rungs)-1].H {
			for i, r := range p.rungs {
				if r == rung && i+1 < len(p.rungs) {
					p.capH, p.capUntil = p.rungs[i+1].H, now.Add(3*time.Minute)
					p.rung = p.rungs[i+1]
					p.note("picture %dx%d -> %dx%d: the encoder makes only %.0f fps", rung.W, rung.H, p.rung.W, p.rung.H, p.encFPS)
					rung = p.rung
					p.slowFrom = time.Time{}
					break
				}
			}
		}
		switch {
		case trouble && (p.fixKbps > 0 || hold):
			// Set by hand or held: say what auto would have reacted to.
			p.calm = now
			if now.Sub(p.troubleAt) >= 5*time.Second {
				p.troubleAt = now
				p.note("trouble at %.1f Mbps (%s): %s", float64(p.kbps)/1000, map[bool]string{true: "set by hand", false: "held for the stream"}[p.fixKbps > 0], worst)
			}
		case p.fixKbps > 0 || hold:
		case trouble:
			p.calm = now
			if now.Sub(p.lastCut) >= 2*time.Second && p.kbps > lkMinKbps {
				p.kbps = max(lkMinKbps, p.kbps*3/4)
				p.lastCut = now
			}
		case now.Sub(p.calm) >= 4*time.Second && now.Sub(p.lastUp) >= 3*time.Second && p.kbps < p.maxKbps:
			p.kbps = min(p.maxKbps, p.kbps*11/10+100)
			p.lastUp = now
			worst = "nobody's picture is suffering"
		}
		if p.kbps != before {
			if p.enc != nil {
				p.enc.SetKbps(p.kbps)
			}
			p.note("bitrate %.1f -> %.1f Mbps: %s", float64(before)/1000, float64(p.kbps)/1000, worst)
			want, wantFPS := p.pick(p.kbps, p.kbps > before)
			down := p.kbps < before && (want.H < rung.H || wantFPS < p.fps)
			up := p.kbps > before && (want.H > rung.H || wantFPS > p.fps)
			if down || up {
				if want.H > rung.H {
					p.prevRung, p.stepUpAt = rung, now
				}
				p.note("picture %dx%d at %d fps -> %dx%d at %d fps", rung.W, rung.H, p.fps, want.W, want.H, wantFPS)
				p.rung, p.fps = want, wantFPS
			}
		}
		if now.Sub(logT) >= 2*time.Second {
			logT = now
			var who []string
			for id, s := range p.reports {
				if now.Sub(s.at) <= 3*time.Second {
					w := fmt.Sprintf("%s %.0f fps %.1f Mbps lost %.1f%% wait %.0f ms", id, s.FPS, s.Kbps/1000, s.Lost, s.JB)
					if s.RT > 0 {
						w += fmt.Sprintf(" round trip %.0f ms", s.RT)
					}
					who = append(who, w)
				}
			}
			log.Printf("call: %.1f Mbps set, %dx%d at %d fps, encoder %.0f fps (%.1f ms a frame); watchers: %s", float64(p.kbps)/1000, p.rung.W, p.rung.H, p.fps, p.encFPS, p.encMs, strings.Join(who, " | "))
		}
		p.mu.Unlock()
	}
}

// windowStall: how long a watched window may show nothing new before the
// sharer is asked about it (a still window, a page being read, is fine for
// a while).
const windowStall = 20 * time.Second

// windowResized checks whether the shared window changed size (its capture
// then fails at the old one) and starts again at the new one.
func (p *lkPub) windowResized() bool {
	w, h, err := avenc.WindowSize(*display)
	w, h = w&^1, h&^1
	if err != nil || w <= 0 || h <= 0 || (w == width && h == height) {
		return false
	}
	p.mu.Lock()
	width, height = w, h
	p.rungs = lkRungs()
	p.rung, p.fps = p.pick(p.kbps, false)
	p.note("the window is now %dx%d", w, h)
	p.mu.Unlock()
	return true
}

// note logs a change for the summary. Call with p.mu held.
func (p *lkPub) note(format string, a ...any) {
	line := fmt.Sprintf("%5.1fs ", time.Since(p.started).Seconds()) + fmt.Sprintf(format, a...)
	p.changes = append(p.changes, line)
	log.Printf("call: %s", line)
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[len(c)/2]
}

// watcher tells the app someone started (on) or stopped watching our
// picture in the call, for its sound (Dev Notes #123).
func watcher(who string, on bool) {
	peer, _ := strconv.ParseInt(who, 10, 64)
	emit(stdioMsg{Type: "watcher", Peer: peer, On: on})
}
