package main

// The stream of a share or Go Live: captured and encoded here on the
// graphics card at full frame rate, and sent straight to each watcher and
// player (direct.go); no server carries it (DESIGN.md 15.6, 16.34). Players
// the host has let in send their controller ("eris-pad"), and every watcher
// reports how the picture arrives ("eris-stats").
//
// The app drives it over stdio: "p2p-start" starts it, "p2p-stop" stops it,
// "allow" lets a player's controller in, and "end" takes it back.
// "quality" sets the picture size, bitrate and frame rate by hand, each one
// or all left automatic (Dev Notes #175); every change goes into the summary
// for the server's diagnostics. A player's app pings ("eris-ping") and we
// answer at once ("eris-pong") with how long encoding takes, so it can show
// how long its own input takes to come back on its screen (Dev Notes #176).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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
	ops         sync.Mutex // one start or stop at a time
	mu          sync.Mutex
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
	leaving               []*lkDirect          // ...being replaced by another of the same member's
	directs               []*lkDirect          // ...those connected, for the frame loop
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
	planPlayers              int          // how many players it's shared by now (replan)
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
	if !p.p2p {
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
	p.mu.Lock()
	cancel, wasP2P := p.cancel, p.p2p
	p.cancel = nil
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
	if wasP2P {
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
		"mode": "p2p", "seconds": secs, "fps": float64(p.frames) / max(secs, 1),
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
		p.replan(id + " plays")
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
	if p.p2p {
		d = nil // they go on watching, and are moved if it's to come another way (DESIGN.md 16.27)
		p.replan(id + " no longer plays")
	}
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

// handle takes one message from a watcher or player on the direct road;
// reply answers a ping the same way.
func (p *lkPub) handle(who, topic string, payload []byte, reply func([]byte)) {
	switch topic {
	case "eris-pad":
		if len(payload) != pad.Size && bytes.HasPrefix(payload, []byte("name ")) {
			// Which controller the player's app reads, and how (pads.js).
			log.Printf("call: player %s's controller: %s", who, strings.TrimSpace(string(payload[5:min(len(payload), 200)])))
			return
		}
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
		if _, was := p.reports[who]; !was {
			watcher(who, true)
		}
		p.reports[who] = s
		if d := p.direct[who]; d != nil {
			d.lossSum += s.Lost
			d.lossN++
		}
		p.mu.Unlock()
	}
}

// stream captures, encodes and publishes until the call ends; a new picture
// size needs a new encoder.
func (p *lkPub) stream(ctx context.Context) {
	for ctx.Err() == nil {
		p.mu.Lock()
		r, kbps, fps, p2p := p.rung, p.kbps, p.fps, p.p2p
		roomy := len(p.players) == 0 // nobody plays: keyframes may take the room they need (avenc/keys.go)
		p.mu.Unlock()
		if !p2p {
			return
		}
		enc, err := avenc.New(*display, width, height, offX, offY, r.W, r.H, fps, kbps, *encoder, roomy)
		if err != nil && avenc.Window != 0 && p.windowResized() {
			continue // a shared window changed size: capture it at its new one
		}
		if err != nil {
			log.Printf("call: %v", err)
			if avenc.Window != 0 {
				emit(stdioMsg{Type: "window-failed", Error: err.Error()})
			}
			emit(stdioMsg{Type: "stream-error", Error: err.Error()})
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
			changed := p.rung != r || p.fps != fps || roomy != (len(p.players) == 0)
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
			if err := p.sendFrame(media.Sample{Data: au, Duration: d}); err != nil && !errors.Is(err, context.Canceled) {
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
		// How it arrives: every 10 minutes while all is well, every 2 s while it
		// isn't (that's when it's read).
		well := os.Getenv("ERIS_LOG_ALL") == ""
		for _, s := range p.reports {
			if now.Sub(s.at) <= 3*time.Second && (s.Lost > 1 || s.JB > 60 || s.FPS < 0.8*float64(p.encFPS)) {
				well = false
			}
		}
		if d := now.Sub(logT); d >= 10*time.Minute || d >= 2*time.Second && !well {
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
