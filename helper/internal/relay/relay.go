// Package relay passes a share on to others (DESIGN.md 16.27): it's given the
// frames as they came, still compressed, and sends them to whoever connects.
// Nothing is decoded or made again, so it costs a member's PC only the
// upload. Used by the app's helper (cmd/ptsend -relay) and by simulated
// members (cmd/crowd).
//
// What it sends stays below what it's told the upload may carry for this:
// more would wait in the home router, in front of whatever else leaves the
// house, a player's controller first of all. When it doesn't fit, whole
// frames are left out until the next full picture, never sent late.
package relay

import (
	"errors"
	"runtime"
	"sync"
	"time"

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
	keyGap  = 2 * time.Second        // a full picture is asked for at most this often, whoever wants it
)

// Relay passes one share on.
type Relay struct {
	// NeedKey asks the share's source for a full picture (someone new, or
	// someone who lost theirs).
	NeedKey func()

	mu      sync.Mutex
	peers   map[string]*peer
	kbps    float64 // what the upload may carry for relaying (0: no limit)
	askedAt time.Time
	pay     codecs.H264Payloader
	vseq    uint16
	aseq    uint16
	q       chan item
	done    chan struct{}
	once    sync.Once

	sent, left int64 // bytes sent; frames left out
}

type peer struct {
	id           string
	pc           *webrtc.PeerConnection
	video, sound *webrtc.TrackLocalStaticRTP
	open         bool
	started      bool // has had a full picture
}

type item struct {
	at   time.Time
	key  bool
	snd  bool
	pkts []*rtp.Packet
}

// New makes a relay that may use kbps of the upload.
func New(kbps float64) *Relay {
	r := &Relay{peers: map[string]*peer{}, kbps: kbps, q: make(chan item, 8192), done: make(chan struct{})}
	go r.run()
	return r
}

// SetNeedKey changes whom a full picture is asked of.
func (r *Relay) SetNeedKey(f func()) { r.mu.Lock(); r.NeedKey = f; r.mu.Unlock() }

// PushPacket passes on one packet as it came, its number and time kept, so
// one that was lost and sent again fits in where it belongs.
func (r *Relay) PushPacket(p *rtp.Packet, sound bool) {
	r.mu.Lock()
	n := 0
	for _, x := range r.peers {
		if x.open {
			n++
		}
	}
	r.mu.Unlock()
	if n == 0 {
		return
	}
	it := item{at: time.Now(), snd: sound, key: !sound && startsPicture(p.Payload), pkts: []*rtp.Packet{p.Clone()}}
	select {
	case r.q <- it:
	default:
		if !sound {
			r.skip()
		}
	}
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

// SetKbps changes what the upload may carry for relaying.
func (r *Relay) SetKbps(k float64) { r.mu.Lock(); r.kbps = k; r.mu.Unlock() }

// Push passes a frame on to everyone connected.
func (r *Relay) Push(f Frame) {
	r.mu.Lock()
	n := 0
	for _, p := range r.peers {
		if p.open {
			n++
		}
	}
	if n == 0 {
		r.mu.Unlock()
		return
	}
	it := item{at: time.Now(), key: f.Key, snd: f.Sound}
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
	select {
	case r.q <- it:
	default: // far behind: this frame is left out (run finds the gap by the next full picture)
		r.skip()
	}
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
	wait := keyGap - time.Since(r.askedAt)
	if wait > 0 || r.NeedKey == nil {
		r.mu.Unlock()
		return
	}
	r.askedAt = time.Now()
	ask := r.NeedKey
	r.mu.Unlock()
	ask()
}

// run sends the frames in order, spread out so that they never leave faster
// than the upload may carry (package pace).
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
		kbps := r.kbps
		to := make([]*peer, 0, len(r.peers))
		waiting := false
		for _, p := range r.peers {
			if !p.open {
				continue
			}
			if !it.snd && !p.started {
				if !it.key {
					waiting = true
					continue
				}
				p.started = true
			}
			to = append(to, p)
		}
		r.mu.Unlock()
		if waiting {
			r.askKey()
		}
		if len(to) == 0 {
			continue
		}
		if time.Since(it.at) > maxWait && !it.snd {
			r.skip()
			continue
		}
		if now := time.Now(); next.Before(now) {
			next = now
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
					if p.sound != nil {
						_ = p.sound.WriteRTP(pk)
					}
				} else {
					_ = p.video.WriteRTP(pk)
				}
				bytes += int64(size)
			}
		}
		r.mu.Lock()
		r.sent += bytes
		r.mu.Unlock()
	}
}

// Offer answers someone who wants the share from us. api is a viewers' one
// (lost packets sent again: sig.APIs). gathered waits for our addresses.
func (r *Relay) Offer(api *webrtc.API, id, offer, stun string, gathered func(*webrtc.PeerConnection) <-chan struct{}) (string, error) {
	r.Drop(id)
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: sig.ICEServers(stun)})
	if err != nil {
		return "", err
	}
	p := &peer{id: id, pc: pc}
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
				switch pk.(type) {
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
			r.askKey()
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
	p.open = false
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
		if p.open {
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
