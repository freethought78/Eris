package main

// -relay: this PC passes a share it's receiving on to others (DESIGN.md
// 16.27, package relay). The share comes in through here (front.go), on its
// way to the app; others' offers come from the app as for any share. A
// process of its own, apart from the one that shares this PC's own screen.

import (
	"bufio"
	"encoding/json"
	"flag"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/webrtc/v4"

	"github.com/freethought78/eris/helper/internal/relay"
	"github.com/freethought78/eris/helper/internal/sig"
)

var (
	relayF    = flag.Bool("relay", false, "pass on a share this PC receives (offers on stdin)")
	relayKbps = flag.Float64("relay-kbps", 0, "with -relay: the most of the upload it may use, in kbps (0: as much as fits)")
	relayUp   = flag.String("relay-up", "", "with -relay: a file to remember in what this PC's upload was seen to take (none: learnt every time)")
)

func runRelay() {
	netw, err := sig.Open(sig.Options{NetProfile: *netSim, UDPPort: *udpPort, Iface: *iface, CallCodec: true})
	var in, out *webrtc.API
	if err == nil {
		in, out, err = netw.Front(*public)
	}
	if err != nil {
		emit(stdioMsg{Type: "error", Error: err.Error()})
		os.Exit(1)
	}
	r := relay.New(*relayKbps)
	r.Note = func(s string) { log.Print("relay: ", s) }
	r.Full = func(id string) { // they need someone else to get it from
		n, _ := strconv.ParseInt(id, 10, 64)
		emit(stdioMsg{Type: "relay-full", Peer: n})
	}
	r.Gone = func(id string) {
		n, _ := strconv.ParseInt(id, 10, 64)
		emit(stdioMsg{Type: "relay-gone", Peer: n})
	}
	up := upload{file: *relayUp}
	r.Learnt = func(kbps float64) {
		up.put(kbps)
		emit(stdioMsg{Type: "relay-line", Kbps: int(kbps)})
	}
	each := func(e interceptor.Factory) (*webrtc.API, error) { return netw.Relay(*public, e) }
	emit(stdioMsg{Type: "relay-ready"})

	go func() {
		var last, wasLeft int64
		var said time.Time
		was := 0
		for range time.Tick(5 * time.Second) {
			n, sent, left := r.Stats()
			if n > 0 && (n != was || left != wasLeft || time.Since(said) >= 10*time.Minute) {
				was, wasLeft, said = n, left, time.Now()
				log.Printf("relay: %d served, %.1f Mbps, %d frames left out so far", n, float64(sent-last)*8/5e6, left)
			}
			last = sent
		}
	}()

	// The app's connections to the share through us: usually one, two while
	// the next takes over (front-keep).
	fronts := map[int64]*front{}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m stdioMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		id := strconv.FormatInt(m.Peer, 10)
		switch m.Type {
		case "relay-offer":
			go func(m stdioMsg) {
				ans, err := r.Offer(each, id, m.SDP, m.URL, addresses)
				if err != nil {
					log.Printf("relay: %s: %v", id, err)
				} else if kbps := up.get(outside(ans)); kbps > 0 {
					r.Known(kbps)
				}
				emit(stdioMsg{Type: "relay-answer", Peer: m.Peer, SDP: ans, Error: errString(err)})
			}(m)
		case "relay-end":
			r.Drop(id)
		case "front-offer": // the app wants a share through us (front.go)
			f, ans, ask, err := startFront(in, out, r, m.SDP, m.URL)
			if err != nil {
				emit(stdioMsg{Type: "front-answer", Peer: m.Peer, Error: err.Error()})
				continue
			}
			fronts[m.Peer].close()
			fronts[m.Peer] = f
			emit(stdioMsg{Type: "front-answer", Peer: m.Peer, SDP: ans})
			emit(stdioMsg{Type: "front-up", Peer: m.Peer, SDP: ask})
			if kbps := up.get(outside(ask)); kbps > 0 { // (seated by it: feeds.js)
				r.Known(kbps)
				emit(stdioMsg{Type: "relay-line", Kbps: int(kbps)})
			}
		case "front-up-answer": // from the sharer, or whoever passes it on to us
			if f := fronts[m.Peer]; f != nil {
				if err := f.in.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.SDP}); err != nil {
					log.Printf("front: %v", err)
				}
			}
		case "front-keep": // the app shows this one now: it's what we pass on, the others go
			f := fronts[m.Peer]
			if f == nil {
				continue
			}
			for n, o := range fronts {
				if o != f {
					o.close()
					delete(fronts, n)
				}
			}
			f.passOn(r)
		case "front-end":
			fronts[m.Peer].close()
			delete(fronts, m.Peer)
		case "stop":
			r.Close()
			for _, f := range fronts {
				f.close()
			}
			time.Sleep(100 * time.Millisecond) // (their goodbyes leave)
			return
		}
	}
	r.Close()
}
