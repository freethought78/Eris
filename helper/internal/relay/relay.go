// Package relay passes a share on to others (DESIGN.md 16.27): it's given the
// frames as they came, still compressed, and sends them to whoever connects.
// Nothing is decoded or made again, so it costs a member's PC only the
// upload. Used by the app's helper (cmd/ptsend -relay) and by simulated
// members (cmd/crowd).
//
// What it sends stays below what the upload takes: more would wait in the
// home router, in front of whatever else leaves the house, a player's
// controller first of all. So nobody is taken on before it's clear that they
// fit: a little is sent to them at first, then more and more, up to what
// they'll need, and at the first few milliseconds that packets begin to wait
// it stops, and they're sent to someone else (Full). When the line gets
// busier later, for whatever reason, the last who came goes first.
package relay

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"github.com/freethought78/eris/helper/internal/pace"
	"github.com/freethought78/eris/helper/internal/sig"
)

// Frame is one received frame of the share.
type Frame struct {
	Sound bool
	Key   bool   // a full picture: one can start watching here
	TS    uint32 // its RTP time, passed on as it is
	Data  []byte // the picture as H.264 with start codes, or one Opus packet
}

const (
	mtu     = 1200
	maxWait = 400 * time.Millisecond // frames waiting longer than this mean the upload can't carry it
	catchUp = 3 * time.Millisecond   // the most that leaves together to make up for lost time
	keyGap  = 2 * time.Second        // a full picture is asked for at most this often, whoever wants it

	tryFor    = 3 * time.Second        // how long trying the line for one more takes
	tryQuiet  = 400 * time.Millisecond // ...after this long of next to nothing, to know the line at rest
	tryStop   = 3.0                    // ms of waiting that ends it
	busyMs    = 8.0                    // ms of waiting, for busyFor, that make us give way
	busyFor   = 400 * time.Millisecond
	fullMs    = 20.0 // ...and this much gives way after fullIn: it's no wobble
	fullIn    = 100 * time.Millisecond
	goneAfter = 2 * time.Second // ...of silence, while we send
	fullFor   = 2 * time.Minute // how long a line found full isn't tried again
)

// Relay passes one share on.
type Relay struct {
	// NeedKey asks the share's source for a full picture (someone new, or
	// someone who lost theirs).
	NeedKey func()
	// Full says someone can't be served (any more): the upload can't take it.
	// They need another who passes it on.
	Full func(id string)
	// Gone says someone went without a word (their PC off, their line down).
	Gone func(id string)
	// Learnt says what the upload is known to take, when that changes.
	Learnt func(kbps float64)
	// Note says what was found out, for the log.
	Note func(string)

	mu      sync.Mutex
	peers   map[string]*peer
	n       int     // counts everyone who came
	max     float64 // the most the upload may carry for relaying, kbps (0: whatever fits)
	good    float64 // what it was seen to take
	bad     float64 // what it was seen not to take, until badTill
	badTill time.Time
	trying  bool
	askedAt time.Time
	pay     codecs.H264Payloader
	vseq    uint16
	aseq    uint16
	asnd    uint16 // the last sound packet's number, as passed on
	aadd    uint16 // what's added to the source's
	afresh  bool   // another source: its numbers go on from the last one's
	lastTS  uint32
	q       chan item
	done    chan struct{}
	once    sync.Once

	// How much one copy of the share is.
	rateAt   time.Time
	rateSum  int
	copyKbps float64

	sent, left int64 // bytes sent; frames left out
}

type peer struct {
	id           string
	n            int
	pc           *webrtc.PeerConnection
	video, sound *webrtc.TrackLocalStaticRTP
	ear          *ear
	open         bool   // connected
	taken        bool   // the upload has room for them
	started      bool   // has had a full picture since
	next, add    uint16 // their own packet numbers: the next one, and what's added to the share's
}

type item struct {
	at   time.Time
	key  bool
	snd  bool
	pkts []*rtp.Packet
}

// New makes a relay. max: the most of the upload it may use, kbps (0: as much
// as fits).
func New(max float64) *Relay {
	r := &Relay{peers: map[string]*peer{}, max: max, q: make(chan item, 8192), done: make(chan struct{}), rateAt: time.Now()}
	go r.run()
	go r.watch()
	return r
}

// SetMax changes the most it may use.
func (r *Relay) SetMax(k float64) { r.mu.Lock(); r.max = k; r.mu.Unlock() }

// SetNeedKey changes whom a full picture is asked of.
func (r *Relay) SetNeedKey(f func()) { r.mu.Lock(); r.NeedKey = f; r.mu.Unlock() }

// Known: what this upload took before (another day).
func (r *Relay) Known(kbps float64) {
	r.mu.Lock()
	if r.good == 0 {
		r.good = kbps
	}
	r.mu.Unlock()
}

// Switch: what's passed on comes from someone else from now on. Everyone we
// serve goes on from its next full picture.
func (r *Relay) Switch() {
	r.mu.Lock()
	r.afresh = true
	r.askedAt = time.Time{}
	for _, p := range r.peers {
		p.started = false
	}
	any := len(r.peers) > 0
	r.mu.Unlock()
	if any {
		r.askKey()
	}
}

// learnt changes what the upload is known to take.
func (r *Relay) learnt(kbps float64) {
	r.mu.Lock()
	was := r.good
	r.good = kbps
	r.mu.Unlock()
	if r.Learnt != nil && was != kbps {
		r.Learnt(kbps)
	}
}

func (r *Relay) note(f string, a ...any) {
	if r.Note != nil {
		r.Note(fmt.Sprintf(f, a...))
	}
}

// push queues packets for whoever is served; r.mu isn't held.
func (r *Relay) push(it item) {
	size := 0
	for _, p := range it.pkts {
		size += p.MarshalSize() + pace.Overhead
	}
	r.mu.Lock()
	if !it.snd {
		r.lastTS = it.pkts[len(it.pkts)-1].Timestamp
	}
	r.rateSum += size
	if d := time.Since(r.rateAt); d >= 1500*time.Millisecond {
		// Nothing came for a while (it has only just begun, or paused): counted
		// from here, or it would look like next to nothing.
		r.rateAt, r.rateSum = time.Now(), 0
	} else if d >= time.Second {
		k := float64(r.rateSum) * 8 / d.Seconds() / 1000
		if r.copyKbps == 0 || k > r.copyKbps {
			r.copyKbps = k
		} else {
			r.copyKbps += (k - r.copyKbps) / 8 // (down slowly: a still screen may move again)
		}
		r.rateAt, r.rateSum = time.Now(), 0
	}
	n := 0
	for _, x := range r.peers {
		if x.taken {
			n++
		}
	}
	r.mu.Unlock()
	if n == 0 {
		return
	}
	select {
	case r.q <- it:
	default: // far behind
		if !it.snd {
			r.skip()
		}
	}
}

// Push passes a frame on to everyone served.
func (r *Relay) Push(f Frame) {
	it := item{at: time.Now(), key: f.Key, snd: f.Sound}
	r.mu.Lock()
	if f.Sound {
		r.aseq++
		it.pkts = []*rtp.Packet{{Header: rtp.Header{Version: 2, SequenceNumber: r.aseq, Timestamp: f.TS}, Payload: f.Data}}
	} else {
		parts := r.pay.Payload(mtu, f.Data)
		for i, b := range parts {
			r.vseq++
			it.pkts = append(it.pkts, &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: r.vseq, Timestamp: f.TS, Marker: i == len(parts)-1}, Payload: b})
		}
	}
	r.mu.Unlock()
	if len(it.pkts) > 0 {
		r.push(it)
	}
}

// PushPacket passes on one packet as it came, its number and time kept, so
// one that was lost and sent again fits in where it belongs.
func (r *Relay) PushPacket(p *rtp.Packet, sound bool) {
	c := p.Clone()
	c.Header.Extensions, c.Header.Extension = nil, false
	if sound {
		r.mu.Lock()
		if r.afresh {
			r.afresh, r.aadd = false, r.asnd+1-c.SequenceNumber
		}
		c.SequenceNumber += r.aadd
		r.asnd = c.SequenceNumber
		r.mu.Unlock()
	}
	r.push(item{at: time.Now(), snd: sound, key: !sound && startsPicture(p.Payload), pkts: []*rtp.Packet{c}})
}

// startsPicture: this packet begins a full picture (its H.264 settings, which
// come right before it, alone or bundled).
func startsPicture(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	switch b[0] & 31 {
	case 7:
		return true
	case 24: // several in one
		for i := 1; i+2 < len(b); {
			n := int(b[i])<<8 | int(b[i+1])
			if b[i+2]&31 == 7 {
				return true
			}
			i += 2 + n
		}
	}
	return false
}

func (r *Relay) skip() {
	r.mu.Lock()
	r.left++
	for _, p := range r.peers {
		p.started = false
	}
	r.mu.Unlock()
	r.askKey()
}

// askKey asks the source for a full picture, not too often.
func (r *Relay) askKey() {
	r.mu.Lock()
	if time.Since(r.askedAt) < keyGap || r.NeedKey == nil {
		r.mu.Unlock()
		return
	}
	r.askedAt = time.Now()
	ask := r.NeedKey
	r.mu.Unlock()
	ask()
}

// run sends the frames in order, spread out: each takes most of the time
// until the next, so they never leave in a burst that others wait behind.
func (r *Relay) run() {
	runtime.LockOSThread()
	next := time.Now()
	for {
		var it item
		select {
		case it = <-r.q:
		case <-r.done:
			return
		}
		r.mu.Lock()
		to := make([]*peer, 0, len(r.peers))
		asking := false
		for _, p := range r.peers {
			if !p.taken {
				continue
			}
			if !it.snd && !p.started {
				if !it.key {
					asking = true
					continue
				}
				p.started = true
				p.add = p.next - it.pkts[0].SequenceNumber
			}
			to = append(to, p)
		}
		kbps := 1.25 * r.copyKbps * float64(len(to))
		if r.max > 0 {
			kbps = min(kbps, r.max)
		}
		r.mu.Unlock()
		if asking {
			r.askKey()
		}
		if len(to) == 0 {
			continue
		}
		if time.Since(it.at) > maxWait && !it.snd {
			r.skip()
			continue
		}
		// A sleep that took too long (Windows' are coarser) is made up for, up
		// to catchUp: starting afresh each time would send too little.
		if from := time.Now().Add(-catchUp); next.Before(from) {
			next = from
		}
		var bytes int64
		for _, pk := range it.pkts {
			size := pk.MarshalSize() + pace.Overhead
			for _, p := range to {
				if kbps > 0 {
					if wait := time.Until(next); wait > pace.MinSleep {
						pace.Sleep(wait)
					}
					next = next.Add(time.Duration(float64(size*8) / kbps * float64(time.Millisecond)))
				}
				if it.snd {
					_ = p.sound.WriteRTP(pk)
				} else {
					c := *pk
					r.mu.Lock()
					c.SequenceNumber += p.add
					if int16(c.SequenceNumber-p.next) >= 0 {
						p.next = c.SequenceNumber + 1
					}
					r.mu.Unlock()
					_ = p.video.WriteRTP(&c)
				}
				bytes += int64(size)
			}
		}
		r.mu.Lock()
		r.sent += bytes
		r.mu.Unlock()
	}
}

// waiting: how long what we send waits in our own upload, ms: what everyone
// we send to sees. (More for one of them alone is their own line.)
func (r *Relay) waiting() (float64, bool) {
	r.mu.Lock()
	ears := make([]*ear, 0, len(r.peers))
	for _, p := range r.peers {
		if p.open {
			ears = append(ears, p.ear)
		}
	}
	r.mu.Unlock()
	least, any := 0.0, false
	for _, e := range ears {
		if ms, ok := e.waiting(); ok && (!any || ms < least) {
			least, any = ms, true
		}
	}
	return least, any
}

// watch takes on whoever came, one at a time, and gives way when the line
// gets busy.
func (r *Relay) watch() {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	var busy time.Time // since when
	var quiet time.Time
	since := time.Now() // all's been well this long
	for {
		select {
		case <-t.C:
		case <-r.done:
			return
		}
		r.mu.Lock()
		var newest, came *peer
		served := 0
		var silent *peer
		for _, p := range r.peers {
			if p.open && p.ear.gone() {
				silent = p
			}
			if p.taken {
				served++
				if newest == nil || p.n > newest.n {
					newest = p
				}
			} else if p.open && (came == nil || p.n < came.n) {
				came = p
			}
		}
		each := r.copyKbps
		r.mu.Unlock()
		if silent != nil {
			r.note("%s went without a word", silent.id)
			r.drop(silent)
			if r.Gone != nil {
				r.Gone(silent.id)
			}
			continue
		}
		if ms, ok := r.waiting(); ok && ms > busyMs && served > 0 && time.Now().After(quiet) {
			if busy.IsZero() {
				busy = time.Now()
			} else if d := time.Since(busy); d > busyFor || ms > fullMs && d > fullIn {
				r.note("the upload is busy (%.0f ms of waiting with %d served): giving way", ms, served)
				r.mu.Lock()
				r.bad, r.badTill = each*float64(served), time.Now().Add(fullFor)
				good := min(r.good, each*float64(served-1))
				r.mu.Unlock()
				r.learnt(good)
				r.turnAway(newest)
				busy, quiet = time.Time{}, time.Now().Add(1500*time.Millisecond)
			}
			continue
		}
		busy = time.Time{}
		if ms, ok := r.waiting(); ok && ms < tryStop && served > 0 {
			// It carries this much without anyone waiting: known, then.
			r.mu.Lock()
			more := each*float64(served) > 1.05*r.good
			r.mu.Unlock()
			if more && time.Since(since) > 2*time.Second {
				r.learnt(each * float64(served))
			}
		} else {
			since = time.Now()
		}
		if came == nil || each == 0 || time.Now().Before(quiet) {
			continue
		}
		if r.fits(came, served, each) {
			r.mu.Lock()
			came.taken = r.peers[came.id] == came && came.open
			r.mu.Unlock()
			r.askKey()
		} else {
			r.turnAway(came)
			quiet = time.Now().Add(500 * time.Millisecond)
		}
	}
}

func (r *Relay) turnAway(p *peer) {
	r.drop(p)
	if r.Full != nil {
		r.Full(p.id)
	}
}

// fits: whether the upload takes one more copy, tried on whoever it's for
// unless it's known.
func (r *Relay) fits(p *peer, served int, each float64) bool {
	want := each * float64(served+1)
	r.mu.Lock()
	good, bad, max := r.good, r.bad, r.max
	if time.Now().After(r.badTill) {
		bad = 0
	}
	r.mu.Unlock()
	if max > 0 && want > max || bad > 0 && want >= 0.97*bad {
		return false
	}
	if want <= good {
		return true
	}
	// Filling: empty packets, growing evenly to a tenth more than they'll need.
	const size = 255 // the most an empty packet can be
	pk := rtp.Packet{Header: rtp.Header{Version: 2, Padding: true, PaddingSize: size}}
	bits := float64((12 + size + pace.Overhead) * 8)
	start, owed, last := time.Now(), 0.0, time.Now()
	over := 0
	hold := 300 * time.Millisecond
	for {
		time.Sleep(2 * time.Millisecond)
		now := time.Now()
		t := now.Sub(start)
		if t > tryQuiet+tryFor+hold {
			break
		}
		rate := 150.0
		if t > tryQuiet {
			rate = most(150, 1.1*each*min(1, float64(t-tryQuiet)/float64(tryFor)))
		}
		owed += rate * float64(now.Sub(last)) / 1e6
		last = now
		r.mu.Lock()
		here := p.open && r.peers[p.id] == p
		ts := r.lastTS
		r.mu.Unlock()
		if !here {
			return false
		}
		for owed >= bits {
			owed -= bits
			pk.SequenceNumber, pk.Timestamp = p.next, ts
			p.next++
			_ = p.video.WriteRTP(&pk)
		}
		if ms, ok := r.waiting(); ok && t > tryQuiet && ms > tryStop {
			if over++; over >= 10 || ms > 2*tryStop { // (20 ms in a row, or plainly)
				had := each*float64(served) + rate
				r.note("no room for one more: packets begin to wait (%.0f ms) at %.1f Mbps", ms, had/1000)
				r.mu.Lock()
				r.bad, r.badTill = want, now.Add(fullFor)
				r.mu.Unlock()
				return false
			}
		} else {
			over = 0
		}
	}
	r.note("room for one more: %.1f Mbps in all", want/1000)
	r.learnt(most(good, want))
	return true
}

func most(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// API makes a connection's WebRTC setup, with e hearing how what we send
// arrives (sig.Net.Relay).
type API func(e interceptor.Factory) (*webrtc.API, error)

// Offer answers someone who wants the share from us. gathered waits
// for our addresses.
func (r *Relay) Offer(api_ API, id, offer, stun string, gathered func(*webrtc.PeerConnection) <-chan struct{}) (string, error) {
	r.Drop(id)
	e := newEar()
	api, err := api_(e)
	if err != nil {
		return "", err
	}
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: sig.ICEServers(stun)})
	if err != nil {
		return "", err
	}
	p := &peer{id: id, pc: pc, ear: e}
	fail := func(err error) (string, error) { pc.Close(); return "", err }
	if p.video, err = webrtc.NewTrackLocalStaticRTP(sig.CallCodec, "video", "eris-relay"); err != nil {
		return fail(err)
	}
	sender, err := pc.AddTrack(p.video)
	if err != nil {
		return fail(err)
	}
	if p.sound, err = webrtc.NewTrackLocalStaticRTP(sig.AudioCodec, "sound", "eris-relay-sound"); err != nil {
		return fail(err)
	}
	if _, err = pc.AddTrack(p.sound); err != nil {
		return fail(err)
	}
	go func() { // a lost picture: from the next full one on
		for {
			pkts, _, err := sender.ReadRTCP()
			if err != nil {
				return
			}
			for _, pk := range pkts {
				switch pk := pk.(type) {
				case *rtcp.TransportLayerCC:
					e.take(pk)
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					r.askKey()
				}
			}
		}
	}()
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			r.mu.Lock()
			p.open = r.peers[id] == p
			r.mu.Unlock()
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed, webrtc.PeerConnectionStateDisconnected:
			r.drop(p)
		}
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return fail(err)
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		return fail(err)
	}
	done := gathered(pc)
	if err := pc.SetLocalDescription(ans); err != nil {
		return fail(err)
	}
	r.mu.Lock()
	r.n++
	p.n = r.n
	r.peers[id] = p
	r.mu.Unlock()
	<-done
	if d := pc.LocalDescription(); d != nil {
		return d.SDP, nil
	}
	return fail(errors.New("closed"))
}

func (r *Relay) drop(p *peer) {
	r.mu.Lock()
	if r.peers[p.id] == p {
		delete(r.peers, p.id)
	}
	p.open, p.taken = false, false
	r.mu.Unlock()
	go p.pc.Close()
}

// Drop ends one member's connection.
func (r *Relay) Drop(id string) {
	r.mu.Lock()
	p := r.peers[id]
	r.mu.Unlock()
	if p != nil {
		r.drop(p)
	}
}

// Stats: how many it serves, bytes sent, frames left out.
func (r *Relay) Stats() (n int, sent, left int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.peers {
		if p.taken {
			n++
		}
	}
	return n, r.sent, r.left
}

// Close ends everything.
func (r *Relay) Close() {
	r.once.Do(func() { close(r.done) })
	r.mu.Lock()
	ps := r.peers
	r.peers = map[string]*peer{}
	r.mu.Unlock()
	for _, p := range ps {
		p.pc.Close()
	}
}
