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
)

func runRelay() {
	netw, err := sig.Open(sig.Options{NetProfile: *netSim, UDPPort: *udpPort, Iface: *iface, CallCodec: true})
	var view *webrtc.API
	if err == nil {
		_, view, err = netw.APIs(*public)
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
	each := func(e interceptor.Factory) (*webrtc.API, error) { return netw.Relay(*public, e) }
	emit(stdioMsg{Type: "relay-ready"})

	go func() {
		var last int64
		for range time.Tick(5 * time.Second) {
			n, sent, left := r.Stats()
			if n > 0 {
				log.Printf("relay: %d served, %.1f Mbps, %d frames left out so far", n, float64(sent-last)*8/5e6, left)
			}
			last = sent
		}
	}()

	var fr *front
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
			go func(peer int64, sdp, stun string) {
				ans, err := r.Offer(each, strconv.FormatInt(peer, 10), sdp, stun, addresses)
				if err != nil {
					log.Printf("relay: %s: %v", id, err)
				}
				emit(stdioMsg{Type: "relay-answer", Peer: peer, SDP: ans, Error: errString(err)})
			}(m.Peer, m.SDP, m.URL)
		case "front-offer": // the app wants a share through us (front.go)
			fr.close()
			f, ans, up, err := startFront(view, r, m.SDP, m.URL)
			if err != nil {
				emit(stdioMsg{Type: "front-answer", Error: err.Error()})
				continue
			}
			fr = f
			emit(stdioMsg{Type: "front-answer", SDP: ans})
			emit(stdioMsg{Type: "front-up", SDP: up})
		case "front-up-answer": // the sharer's
			if fr != nil {
				if err := fr.in.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.SDP}); err != nil {
					log.Printf("front: %v", err)
				}
			}
		case "front-end":
			fr.close()
			fr = nil
		case "relay-end":
			r.Drop(id)
		case "relay-kbps":
			r.SetMax(float64(m.Kbps))
		}
	}
	r.Close()
}
