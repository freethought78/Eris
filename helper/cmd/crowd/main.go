// Command crowd is one simulated member (DESIGN.md 16.27): it joins a server
// and its call as a real member's app does, gets a share from whoever the
// sharer's app says (the sharer, or a member passing it on), passes it on
// itself when sent someone, and counts what arrives. For tests only (app/test-relay.sh): never
// shipped. Nothing is decoded or played.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"github.com/freethought78/eris/helper/internal/relay"
	"github.com/freethought78/eris/helper/internal/sig"
)

var (
	server  = flag.String("server", "10.9.0.1:7300", "the server")
	name    = flag.String("name", "Member", "this member's name")
	line    = flag.Float64("line", 0, "what its upload is known to take from before, kbps")
	can     = flag.Bool("can", true, "it can pass the share on")
	resend  = flag.Bool("resend", true, "ask for lost packets again")
	kbps    = flag.Float64("relay-kbps", 0, "the most of its upload this member may use for passing it on (0: as much as fits)")
	seconds = flag.Int("seconds", 0, "stop after this long (0: when told)")
)

type app struct {
	ws      *websocket.Conn
	mu      sync.Mutex
	members map[int64]string
	shares  map[int64]bool
	me      int64
	room    int64
	sharer  int64
	cur     *feed          // what we get now
	next    *feed          // what's to take over from it
	allowed map[int64]bool // who the sharer sent to us
	r       *relay.Relay
	net     *sig.Net
	c       counts
	log     []string // from whom we got it, and when
	bad     *feed    // told on already
}

// feed: one connection to the share, from the sharer or someone passing it on.
type feed struct {
	pc    *webrtc.PeerConnection
	offer map[string]any
	via   int64 // 0: the sharer
	on    bool  // its picture is there
	last  time.Time
}

// counts: what arrived.
type counts struct {
	start        time.Time // asked
	first        time.Time // first full picture complete
	frames, keys int
	pkts, lost   int
	bytes        int64
	gaps         []float64 // ms between frames completing
	last         time.Time
	freezes      int
	behind       []float64 // how much later than its best a frame came, ms
	base         float64
	haveBase     bool
	ts0          uint32
	sound        int
	broken       int // frames with a hole in them
}

func (a *app) send(v any) {
	b, _ := json.Marshal(v)
	a.ws.Write(context.Background(), websocket.MessageText, b)
}
func (a *app) signal(to int64, data any) {
	a.send(map[string]any{"type": "signal", "to": to, "data": data})
}

func main() {
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)
	insecure := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: 20 * time.Second}
	body, _ := json.Marshal(map[string]string{"name": *name})
	resp, err := insecure.Post("https://"+*server+"/api/join", "application/json", bytes.NewReader(body))
	if err != nil {
		log.Fatal(err)
	}
	var in struct {
		Token string `json:"token"`
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&in)
	if in.Token == "" {
		log.Fatalf("join: %d %s", resp.StatusCode, in.Error)
	}
	netw, err := sig.Open(sig.Options{CallCodec: true})
	if err != nil {
		log.Fatal(err)
	}
	a := &app{allowed: map[int64]bool{}, members: map[int64]string{}, shares: map[int64]bool{}, net: netw, r: relay.New(*kbps)}
	a.r.NeedKey = a.pli
	a.r.Note = func(s string) { log.Print("relay: ", s) }
	a.r.Full = func(id string) {
		n, _ := strconv.ParseInt(id, 10, 64)
		a.signal(a.sharer, map[string]any{"kind": "relay-room", "full": true})
		a.signal(n, map[string]any{"kind": "relay-full", "of": a.sharer})
	}
	a.r.Gone = func(id string) {
		n, _ := strconv.ParseInt(id, 10, 64)
		a.signal(a.sharer, map[string]any{"kind": "relay-room", "gone": n})
	}
	a.r.Learnt = func(k float64) { a.signal(a.sharer, map[string]any{"kind": "relay-room", "kbps": int(k)}) }
	insecure.Timeout = 0
	if a.ws, _, err = websocket.Dial(context.Background(), "wss://"+*server+"/api/ws", &websocket.DialOptions{HTTPClient: insecure}); err != nil {
		log.Fatal(err)
	}
	a.ws.SetReadLimit(16 << 20)
	a.send(map[string]any{"type": "auth", "token": in.Token, "bot": true})
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
	go func() {
		if *seconds > 0 {
			select {
			case <-stop:
			case <-time.After(time.Duration(*seconds) * time.Second):
			}
		} else {
			<-stop
		}
		a.report()
		os.Exit(0)
	}()
	for {
		_, b, err := a.ws.Read(context.Background())
		if err != nil {
			log.Fatal(err)
		}
		a.handle(b)
	}
}

func (a *app) handle(b []byte) {
	var m struct {
		Type    string `json:"type"`
		You     struct{ ID int64 }
		Members []struct {
			ID   int64
			Name string
		}
		Member struct {
			ID   int64
			Name string
		}
		Rooms  []struct{ ID int64 }
		Shares []struct {
			MemberID int64 `json:"member_id"`
		}
		MemberID int64 `json:"member_id"`
		On       bool
		From     int64
		Data     struct {
			Kind, SDP, Error   string
			Of, From, ID, Lost int64
			Front, Stopped     bool
		}
	}
	if json.Unmarshal(b, &m) != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch m.Type {
	case "hello":
		a.me = m.You.ID
		for _, x := range m.Members {
			a.members[x.ID] = x.Name
		}
		for _, s := range m.Shares {
			a.shares[s.MemberID] = true
		}
		a.room = m.Rooms[0].ID
		a.send(map[string]any{"type": "voice", "room_id": a.room})
		go a.try()
	case "presence":
		a.members[m.Member.ID] = m.Member.Name
	case "share":
		if m.On {
			a.shares[m.MemberID] = true
		} else {
			delete(a.shares, m.MemberID)
		}
	case "signal":
		if strings.HasPrefix(m.Data.Kind, "watch-") && m.From != a.sharer && m.Data.Kind != "watch-offer" {
			return
		}
		f := a.next
		if f == nil && a.cur != nil && !a.cur.on {
			f = a.cur
		}
		switch m.Data.Kind {
		case "watch-answer", "relay-answer":
			if f == nil || (m.Data.Kind == "relay-answer") != (f.via == m.From) {
				return
			}
			if m.Data.Error != "" {
				log.Printf("refused by %s: %s", a.members[m.From], m.Data.Error)
				a.lost(m.From)
				return
			}
			if err := f.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.Data.SDP}); err != nil {
				log.Print(err)
			}
		case "watch-from":
			if f != nil {
				f.via = m.Data.From
				a.signal(f.via, map[string]any{"kind": "relay-offer", "of": a.sharer, "sdp": f.offer["sdp"]})
			}
		case "watch-wait":
			if m.Data.Stopped && a.cur != nil && a.cur.on {
				a.note("stopped")
				a.ask(false, 0)
			} else if a.next != nil && a.cur != nil && a.cur.on {
				a.next.pc.Close()
				a.next = nil
			} else if f != nil {
				a.note("waits")
				time.AfterFunc(10*time.Second, func() {
					a.mu.Lock()
					defer a.mu.Unlock()
					if f == a.cur && !f.on && f.via == 0 {
						a.signal(a.sharer, f.offer)
					}
				})
			}
		case "watch-move":
			if f != nil && f.via == 0 && a.next == nil {
				a.signal(a.sharer, f.offer)
				return
			}
			if a.cur != nil {
				a.ask(a.cur.on, m.Data.Lost)
			}
		case "relay-full": // no room for us there (any more)
			log.Printf("no room at %s", a.members[m.From])
			a.lost(m.From)
		case "relay-for":
			a.allowed[m.Data.ID] = true
		case "relay-not":
			delete(a.allowed, m.Data.ID)
			a.r.Drop(fmt.Sprint(m.Data.ID))
		case "relay-offer":
			if !a.allowed[m.From] || a.cur == nil || !a.cur.on {
				a.signal(m.From, map[string]any{"kind": "relay-answer", "of": m.Data.Of, "error": "isn't passing that on"})
				return
			}
			go func(from, of int64, sdp string) {
				ans, err := a.r.Offer(func(e interceptor.Factory) (*webrtc.API, error) { return a.net.Relay("", e) }, fmt.Sprint(from), sdp, "", webrtc.GatheringCompletePromise)
				out := map[string]any{"kind": "relay-answer", "of": of, "sdp": ans}
				if err != nil {
					out["error"] = err.Error()
				}
				a.signal(from, out)
			}(m.From, m.Data.Of, m.Data.SDP)
		case "dv-offer": // (no voices here)
			a.signal(m.From, map[string]any{"kind": "dv-no", "error": "simulated"})
		}
	}
}

// note: what happened to where we get it from, for the report.
func (a *app) note(s string) {
	log.Print(s)
	a.log = append(a.log, fmt.Sprintf("%.1f s: %s", time.Since(a.c.start).Seconds(), s))
}

// lost: that member can't give it to us (any more): the sharer is asked again,
// or told, when what we have goes on.
func (a *app) lost(from int64) {
	if a.next != nil && a.next.via == from {
		a.next.pc.Close()
		a.next = nil
		if a.cur != nil && a.cur.on && a.cur != a.bad {
			a.signal(a.sharer, map[string]any{"kind": "watch-on", "from": a.cur.via, "lost": from})
			return
		}
		a.ask(a.cur != nil, from)
	} else if a.cur != nil && a.cur.via == from && a.next == nil {
		a.bad = a.cur
		a.note("lost " + a.members[from])
		a.ask(a.cur.on, from)
	}
}

// watch leaves whoever passes it on when nothing comes any more.
func (a *app) watch() {
	for range time.Tick(250 * time.Millisecond) {
		a.mu.Lock()
		if f := a.cur; f != nil && f.on && f.via != 0 && f != a.bad && a.next == nil && time.Since(f.last) > 2*time.Second {
			a.lost(f.via)
		}
		a.mu.Unlock()
	}
}

// on: a feed's picture is there.
func (a *app) on(f *feed) {
	f.on = true
	if f == a.next {
		old := a.cur
		a.cur, a.next = f, nil
		if old != nil {
			go old.pc.Close()
		}
	}
	who := "the sharer"
	if f.via != 0 {
		who = a.members[f.via]
	}
	a.note("from " + who)
	a.signal(a.sharer, map[string]any{"kind": "watch-on", "from": f.via})
	if *line > 0 {
		a.r.Known(*line)
		a.signal(a.sharer, map[string]any{"kind": "relay-room", "kbps": int(*line)})
		*line = 0
	}
}

// try asks for the share once there is one.
func (a *app) try() {
	go a.watch()
	for {
		a.mu.Lock()
		for id := range a.shares {
			a.sharer = id
		}
		if a.sharer != 0 {
			a.c = counts{start: time.Now()}
			a.ask(false, 0)
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
		time.Sleep(200 * time.Millisecond)
	}
}

func (a *app) ask(beside bool, lost int64) {
	if err := a.connect(beside, lost); err != nil {
		log.Print(err)
	}
}

// connect asks the sharer for their share; beside: what we have goes on until
// the new one's picture is there.
func (a *app) connect(beside bool, lost int64) error {
	m := &webrtc.MediaEngine{}
	for _, c := range []webrtc.RTPCodecParameters{{RTPCodecCapability: sig.ViewerCodec, PayloadType: sig.PayloadCall}, {RTPCodecCapability: sig.ViewerRTX, PayloadType: sig.PayloadRTX}} {
		if err := m.RegisterCodec(c, webrtc.RTPCodecTypeVideo); err != nil {
			return err
		}
	}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: sig.AudioCodec, PayloadType: sig.PayloadAudio}, webrtc.RTPCodecTypeAudio); err != nil {
		return err
	}
	ir := &interceptor.Registry{}
	if err := webrtc.ConfigureRTCPReports(ir); err != nil {
		return err
	}
	if err := webrtc.ConfigureTWCCSender(m, ir); err != nil { // says when each packet came, as a browser does
		return err
	}
	if *resend {
		g, err := nack.NewGeneratorInterceptor()
		if err != nil {
			return err
		}
		ir.Add(g)
	}
	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(ir)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return err
	}
	f := &feed{pc: pc}
	if a.next != nil {
		a.next.pc.Close()
		a.next = nil
	}
	if beside {
		a.next = f
	} else {
		if a.cur != nil {
			a.cur.pc.Close()
		}
		a.cur = f
	}
	recv := webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}
	pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, recv)
	pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, recv)
	pc.CreateDataChannel("eris-stats", nil)
	unordered, never := false, uint16(0)
	if dc, err := pc.CreateDataChannel("eris-probe", &webrtc.DataChannelInit{Ordered: &unordered, MaxRetransmits: &never}); err == nil {
		lineTest(dc)
	}
	pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if t.Kind() == webrtc.RTPCodecTypeAudio {
			a.sound(f, t)
		} else {
			a.picture(f, t)
		}
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) { log.Printf("%s: %s", *name, s) })
	o, err := pc.CreateOffer(nil)
	if err != nil {
		return err
	}
	done := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(o); err != nil {
		return err
	}
	go func() {
		<-done
		// (specs: a viewer, as the app says it)
		a.mu.Lock()
		f.offer = map[string]any{"kind": "watch-offer", "sdp": pc.LocalDescription().SDP, "can": *can, "able": *can, "specs": map[string]any{"w": 1920, "h": 1080, "hz": 60, "hw": true}}
		a.mu.Unlock()
		first := map[string]any{"lost": lost}
		for k, v := range f.offer {
			first[k] = v
		}
		a.signal(a.sharer, first)
	}()
	return nil
}

// lineTest answers the sharer's line test as the app does (upfront.js).
func lineTest(dc *webrtc.DataChannel) {
	var mu sync.Mutex
	var first, last time.Time
	var n, top, bytes int
	bins := map[int]int{}
	over := false
	finish := func() {
		mu.Lock()
		defer mu.Unlock()
		if over || n == 0 {
			return
		}
		over = true
		peak, ms := 0, float64(last.Sub(first))/1e6
		for i := 0; i+4 <= int(ms/50)+1; i++ {
			peak = max(peak, bins[i]+bins[i+1]+bins[i+2]+bins[i+3])
		}
		b, _ := json.Marshal(map[string]any{"kbps": peak * 8 / 200, "avg": int(float64(bytes*8) / max(ms, 1)), "lost": max(0, 1-float64(n)/float64(top+1)), "n": n, "ms": int(ms)})
		for range 3 {
			dc.Send(b)
		}
	}
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		if len(m.Data) >= 5 && m.Data[0] == 2 {
			go finish()
			return
		}
		if len(m.Data) < 13 || m.Data[0] != 1 {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		last = time.Now()
		if n == 0 {
			first = last
			time.AfterFunc(5*time.Second, finish)
		}
		n++
		bytes += len(m.Data)
		top = max(top, int(binary.BigEndian.Uint32(m.Data[1:])))
		bins[int(last.Sub(first)/(50*time.Millisecond))] += len(m.Data)
	})
}

// pli asks whoever gives us the share for a full picture.
func (a *app) pli() {
	a.mu.Lock()
	f := a.cur
	a.mu.Unlock()
	if f == nil {
		return
	}
	pliTo(f.pc)
}

func pliTo(pc *webrtc.PeerConnection) {
	for _, r := range pc.GetReceivers() {
		if t := r.Track(); t != nil && t.Kind() == webrtc.RTPCodecTypeVideo {
			pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(t.SSRC())}})
		}
	}
}

func (a *app) sound(f *feed, t *webrtc.TrackRemote) {
	for {
		p, _, err := t.ReadRTP()
		if err != nil {
			return
		}
		a.mu.Lock()
		mine := f == a.cur
		if mine {
			a.c.sound++
		}
		a.mu.Unlock()
		if mine {
			a.r.Push(relay.Frame{Sound: true, TS: p.Timestamp, Data: p.Payload})
		}
	}
}

// picture puts the packets in order (waiting a little for lost ones sent
// again), makes frames of them, counts them, and passes them on.
func (a *app) picture(f *feed, t *webrtc.TrackRemote) {
	const hold = 300 * time.Millisecond // how long a missing packet is waited for
	type got struct {
		p  *rtp.Packet
		at time.Time
	}
	wait := map[uint16]got{}
	var next uint16
	var have, hole bool
	var depack codecs.H264Packet
	var data []byte
	var gapAt time.Time
	take := func(g got) {
		b, err := depack.Unmarshal(g.p.Payload)
		if err == nil {
			data = append(data, b...)
		}
		if !g.p.Marker {
			return
		}
		fr := relay.Frame{TS: g.p.Timestamp, Data: data, Key: isKey(data)}
		data = nil
		a.mu.Lock()
		f.last = time.Now()
		if fr.Key && !hole && !f.on && (f == a.cur || f == a.next) {
			a.on(f)
			go a.r.Switch()
		}
		mine := f == a.cur && f.on
		if mine {
			a.c.frame(fr, hole, time.Now())
		}
		a.mu.Unlock()
		if hole {
			hole = false
			pliTo(f.pc)
		} else if mine {
			a.r.Push(fr)
		}
	}
	for {
		p, _, err := t.ReadRTP()
		if err != nil {
			return
		}
		a.mu.Lock()
		a.c.pkts++
		a.c.bytes += int64(p.MarshalSize())
		a.mu.Unlock()
		if !have {
			next, have = p.SequenceNumber, true
		}
		if int16(p.SequenceNumber-next) < 0 {
			continue
		}
		wait[p.SequenceNumber] = got{p.Clone(), time.Now()}
		for {
			if g, ok := wait[next]; ok {
				delete(wait, next)
				next++
				gapAt = time.Time{}
				take(g)
				continue
			}
			if len(wait) == 0 {
				break
			}
			if gapAt.IsZero() {
				gapAt = time.Now()
			}
			if time.Since(gapAt) < hold {
				break
			}
			next++ // given up on
			hole = true
			a.mu.Lock()
			a.c.lost++
			a.mu.Unlock()
		}
	}
}

func isKey(b []byte) bool {
	for i := 0; i+3 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 && b[i+3]&31 == 5 {
			return true
		}
	}
	return false
}

func (c *counts) frame(f relay.Frame, hole bool, now time.Time) {
	if hole {
		c.broken++
	}
	if f.Key {
		c.keys++
		if c.first.IsZero() {
			c.first, c.last, c.ts0 = now, now, f.TS
		}
	}
	if c.first.IsZero() {
		return
	}
	c.frames++
	g := float64(now.Sub(c.last)) / 1e6
	c.gaps = append(c.gaps, g)
	if g > 250 {
		c.freezes++
	}
	c.last = now
	b := float64(now.Sub(c.first))/1e6 - float64(int32(f.TS-c.ts0))/90
	if !c.haveBase || b < c.base {
		c.base, c.haveBase = b, true
	}
	c.behind = append(c.behind, b)
}

func pct(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[min(len(s)-1, int(p*float64(len(s))))]
}

func (a *app) report() {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.c
	r := func(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
	out := map[string]any{"name": *name, "way": a.log, "frames": c.frames}
	if !c.first.IsZero() {
		secs := c.last.Sub(c.first).Seconds()
		out["first_picture_s"] = r(c.first.Sub(c.start).Seconds())
		out["seconds"] = r(secs)
		out["fps"] = r(float64(c.frames-1) / max(secs, 0.001))
		out["mbps"] = r(float64(c.bytes) * 8 / 1e6 / max(time.Since(c.start).Seconds(), 1))
		out["freezes"], out["broken"], out["lost"], out["keys"], out["sound"] = c.freezes, c.broken, c.lost, c.keys, c.sound
		out["worst_gap_ms"] = r(pct(c.gaps, 1))
		out["jitter_p95_ms"] = r(pct(c.behind, 0.95) - c.base)
	}
	if n, sent, left := a.r.Stats(); n > 0 || sent > 0 {
		out["serves"], out["sent_mb"], out["left_out"] = n, r(float64(sent)/1e6), left
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
}
