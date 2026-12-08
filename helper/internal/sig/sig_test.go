package sig

import (
	"strings"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// A watcher asks for a packet again (a NACK): through the viewers' API it
// comes again, through the players' API it doesn't (a player never waits
// for one). The answer to the watcher says re-sends are on; the player's
// doesn't. Two connections on this PC's own network card.
func TestViewersGetResends(t *testing.T) {
	plain, resend, _, err := NewAPIs(Options{CallCodec: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		api    *webrtc.API
		resent bool
	}{{"viewer", resend, true}, {"player", plain, false}} {
		got, answer := askAgain(t, c.api)
		if strings.Contains(answer, "a=rtcp-fb:103 nack\r\n") != c.resent {
			t.Errorf("%s: the answer's re-send line (want %v):\n%s", c.name, c.resent, answer)
		}
		if got != c.resent {
			t.Errorf("%s: the packet asked for came again: %v, want %v", c.name, got, c.resent)
		}
	}
}

// askAgain connects a watcher (an app-like receiver offering re-sends) to
// api, sends 50 packets, asks for packet 10 again, and says whether a
// second copy of it arrived.
func askAgain(t *testing.T, api *webrtc.API) (bool, string) {
	t.Helper()
	m := &webrtc.MediaEngine{}
	for _, c := range []webrtc.RTPCodecParameters{{RTPCodecCapability: ViewerCodec, PayloadType: PayloadCall}, {RTPCodecCapability: ViewerRTX, PayloadType: PayloadRTX}} {
		if err := m.RegisterCodec(c, webrtc.RTPCodecTypeVideo); err != nil {
			t.Fatal(err)
		}
	}
	var se webrtc.SettingEngine
	se.SetInterfaceFilter(func(name string) bool { return !virtual(name) })
	rx, err := webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithSettingEngine(se)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer rx.Close()
	if _, err := rx.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		t.Fatal(err)
	}
	tx, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	track, err := webrtc.NewTrackLocalStaticRTP(CallCodec, "video", "eris-test")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := tx.AddTrack(track)
	if err != nil {
		t.Fatal(err)
	}
	go func() { // (the sender's reports must be read for them to be handled)
		for {
			if _, _, err := sender.ReadRTCP(); err != nil {
				return
			}
		}
	}()
	copies := make(chan uint16, 256)
	rx.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			p, _, err := tr.ReadRTP()
			if err != nil {
				return
			}
			copies <- p.SequenceNumber
			if p.SequenceNumber == 10 {
				_ = rx.WriteRTCP([]rtcp.Packet{&rtcp.TransportLayerNack{MediaSSRC: uint32(tr.SSRC()), Nacks: rtcp.NackPairsFromSequenceNumbers([]uint16{10})}})
			}
		}
	})
	connect(t, rx, tx)
	answer := tx.LocalDescription().SDP
	for i := 0; i < 50; i++ { // (until the connection carries them, some are dropped)
		_ = track.WriteRTP(&rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: PayloadCall, SequenceNumber: uint16(i), Timestamp: uint32(i * 1500), SSRC: 1}, Payload: []byte{0x65, byte(i)}})
		time.Sleep(20 * time.Millisecond)
	}
	seen := 0
	deadline := time.After(2 * time.Second)
	for {
		select {
		case s := <-copies:
			if s == 10 {
				seen++
			}
		case <-deadline:
			if seen == 0 {
				t.Fatal("packet 10 never arrived at all")
			}
			return seen > 1, answer
		}
	}
}

// connect: offer, answer, and wait until both sides are connected.
func connect(t *testing.T, rx, tx *webrtc.PeerConnection) {
	t.Helper()
	up := make(chan struct{}, 2)
	for _, pc := range []*webrtc.PeerConnection{rx, tx} {
		pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
			if s == webrtc.PeerConnectionStateConnected {
				up <- struct{}{}
			}
		})
	}
	offer, err := rx.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	done := webrtc.GatheringCompletePromise(rx)
	if err := rx.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	<-done
	if err := tx.SetRemoteDescription(*rx.LocalDescription()); err != nil {
		t.Fatal(err)
	}
	ans, err := tx.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	done = webrtc.GatheringCompletePromise(tx)
	if err := tx.SetLocalDescription(ans); err != nil {
		t.Fatal(err)
	}
	<-done
	if err := rx.SetRemoteDescription(*tx.LocalDescription()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-up:
		case <-time.After(10 * time.Second):
			t.Fatal("not connected in 10 s")
		}
	}
}
