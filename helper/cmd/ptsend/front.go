package main

// The front (DESIGN.md 16.27): a share this PC watches or plays comes in
// through the relaying helper, which hands each packet to the app the moment
// it arrives, and keeps it for passing on. The app connects to us as it would
// to the sharer; we connect to the sharer as the app would. Nothing waits
// for a whole frame and nothing is decoded, so it costs a fraction of a
// millisecond; the other way, taking the frames out of the app, cost a player
// 2.5 ms on every one (measured 2026-12-23).
//
// The app's data channels (controller, reports, pings, the line test) are
// carried across as they are. Lost packets are asked for by the app; what we
// don't have, we ask the sharer for.

import (
	"errors"
	"log"
	"sync"
	"sync/atomic"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"

	"github.com/freethought78/eris/helper/internal/relay"
	"github.com/freethought78/eris/helper/internal/sig"
)

var frontTopics = []string{"eris-pad", "eris-stats", "eris-ping", "eris-probe"}

type front struct {
	in, out *webrtc.PeerConnection // from the sharer (or whoever passes it on to us); to the app
	source  atomic.Bool            // this one is what we pass on
	ssrc    atomic.Uint32          // the picture's
}

// passOn makes this the one others get. They go on from its next full picture.
func (f *front) passOn(r *relay.Relay) {
	if f.source.Swap(true) {
		return
	}
	r.SetNeedKey(func() {
		if s := f.ssrc.Load(); s != 0 {
			_ = f.in.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: s}})
		}
	})
	r.Switch()
}

func (f *front) close() {
	if f != nil {
		f.in.Close()
		f.out.Close()
	}
}

// startFront answers the app's offer, and gives the offer to send the sharer.
func startFront(inAPI, outAPI *webrtc.API, r *relay.Relay, offer, stun string) (f *front, answer, up string, err error) {
	f = &front{}
	if f.in, err = inAPI.NewPeerConnection(webrtc.Configuration{ICEServers: sig.ICEServers(stun)}); err != nil {
		return nil, "", "", err
	}
	if f.out, err = outAPI.NewPeerConnection(webrtc.Configuration{}); err != nil {
		f.in.Close()
		return nil, "", "", err
	}
	fail := func(err error) (*front, string, string, error) { f.close(); return nil, "", "", err }
	video, err := webrtc.NewTrackLocalStaticRTP(sig.CallCodec, "video", "eris-front")
	if err != nil {
		return fail(err)
	}
	sound, err := webrtc.NewTrackLocalStaticRTP(sig.AudioCodec, "sound", "eris-front-sound")
	if err != nil {
		return fail(err)
	}
	vs, err := f.out.AddTrack(video)
	if err != nil {
		return fail(err)
	}
	if _, err = f.out.AddTrack(sound); err != nil {
		return fail(err)
	}

	// The data channels, both ways.
	un, zero := false, uint16(0)
	var mu sync.Mutex
	local := map[string]*webrtc.DataChannel{}
	remote := map[string]*webrtc.DataChannel{}
	early := map[string][][]byte{} // from the app before the sharer's end opened
	for _, t := range frontTopics {
		dc, err := f.in.CreateDataChannel(t, &webrtc.DataChannelInit{Ordered: &un, MaxRetransmits: &zero})
		if err != nil {
			return fail(err)
		}
		remote[t] = dc
		dc.OnMessage(func(m webrtc.DataChannelMessage) {
			mu.Lock()
			l := local[t]
			mu.Unlock()
			if l == nil {
				return
			}
			if m.IsString {
				_ = l.SendText(string(m.Data))
			} else {
				_ = l.Send(m.Data)
			}
		})
		dc.OnOpen(func() {
			mu.Lock()
			e := early[t]
			delete(early, t)
			mu.Unlock()
			for _, b := range e {
				_ = dc.Send(b)
			}
		})
	}
	f.out.OnDataChannel(func(dc *webrtc.DataChannel) {
		t := dc.Label()
		to := remote[t]
		if to == nil {
			return
		}
		dc.OnOpen(func() { mu.Lock(); local[t] = dc; mu.Unlock() })
		dc.OnMessage(func(m webrtc.DataChannelMessage) {
			if to.ReadyState() != webrtc.DataChannelStateOpen {
				mu.Lock()
				if len(early[t]) < 16 {
					early[t] = append(early[t], m.Data)
				}
				mu.Unlock()
				return
			}
			_ = to.Send(m.Data)
		})
	})

	recv := webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}
	if _, err = f.in.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, recv); err != nil {
		return fail(err)
	}
	if _, err = f.in.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, recv); err != nil {
		return fail(err)
	}
	f.in.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		to, snd := video, t.Kind() == webrtc.RTPCodecTypeAudio
		if snd {
			to = sound
		} else {
			// What the app asks of the picture, the sharer is asked: lost
			// packets again, or a full picture.
			ask := func(p rtcp.Packet) { _ = f.in.WriteRTCP([]rtcp.Packet{p}) }
			f.ssrc.Store(uint32(t.SSRC()))
			go func() {
				for {
					ps, _, err := vs.ReadRTCP()
					if err != nil {
						return
					}
					for _, p := range ps {
						switch p := p.(type) {
						case *rtcp.TransportLayerNack:
							ask(&rtcp.TransportLayerNack{MediaSSRC: uint32(t.SSRC()), Nacks: p.Nacks})
						case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
							ask(&rtcp.PictureLossIndication{MediaSSRC: uint32(t.SSRC())})
						}
					}
				}
			}()
		}
		for {
			p, _, err := t.ReadRTP()
			if err != nil {
				return
			}
			_ = to.WriteRTP(p) // the app first, always
			if f.source.Load() {
				r.PushPacket(p, snd)
			}
		}
	})
	f.in.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		log.Printf("front: from the sharer: %s", st)
		if st == webrtc.PeerConnectionStateFailed || st == webrtc.PeerConnectionStateClosed {
			f.out.Close() // (the app sees its share drop, and tries again)
		}
	})
	f.out.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		log.Printf("front: to the app: %s", st)
		if st == webrtc.PeerConnectionStateFailed || st == webrtc.PeerConnectionStateClosed {
			f.in.Close()
		}
	})

	if err = f.out.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return fail(err)
	}
	ans, err := f.out.CreateAnswer(nil)
	if err != nil {
		return fail(err)
	}
	of, err := f.in.CreateOffer(nil)
	if err != nil {
		return fail(err)
	}
	a, b := addresses(f.out), addresses(f.in)
	if err = errors.Join(f.out.SetLocalDescription(ans), f.in.SetLocalDescription(of)); err != nil {
		return fail(err)
	}
	<-a
	<-b
	return f, f.out.LocalDescription().SDP, f.in.LocalDescription().SDP, nil
}
