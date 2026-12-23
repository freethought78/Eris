// Package sig holds what the sender and receiver must agree on: the codec, the
// WebRTC setup, and the one-shot offer/answer exchange over HTTP.
package sig

import (
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/freethought78/eris/helper/internal/netsim"
	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/sdp/v3"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v4"
)

// Codec is the only video codec either side offers. The player can ask for a
// keyframe (PLI) but never for a re-send: waiting for one costs a round trip
// (DESIGN.md 5.6).
var Codec = webrtc.RTPCodecCapability{
	MimeType:     webrtc.MimeTypeH264,
	ClockRate:    90000,
	SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=640032",
	RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack", Parameter: "pli"}},
}

// CallCodec is the picture sent straight to a player who plays through the
// call (the direct road, cmd/ptsend/direct.go): the same frames the call
// gets, labelled as the call's are, which every Chromium offers. No
// re-sends either: a lost frame is followed by the next, or a keyframe.
var CallCodec = webrtc.RTPCodecCapability{
	MimeType:     webrtc.MimeTypeH264,
	ClockRate:    90000,
	SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
	RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack", Parameter: "pli"}},
}

// ViewerCodec is CallCodec for someone watching a share (not playing):
// their app may also ask for a lost packet again (NACK). For a viewer a
// re-send costs one round trip on that frame; without it, a single lost
// packet freezes the picture until a whole new one comes (Chunk's freezes,
// 2026-12-08: 0.2-2% loss froze it every few seconds).
var ViewerCodec = webrtc.RTPCodecCapability{
	MimeType:     CallCodec.MimeType,
	ClockRate:    CallCodec.ClockRate,
	SDPFmtpLine:  CallCodec.SDPFmtpLine,
	RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}},
}

// ViewerRTX carries the re-sent packets in a stream of their own (RTX), as
// browsers expect: re-sent in the picture's own stream, a packet would look
// like a replay to the receiver's encryption and be dropped.
var ViewerRTX = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=103"}

// ResendPackets: how many sent packets are kept for re-sending, per viewer
// (a power of two): about a second of a 16 Mbps picture.
const ResendPackets = 2048

// FECCodec is the recovery-packet stream (package fec), sent alongside the
// video. Only Eris understands it.
var FECCodec = webrtc.RTPCodecCapability{MimeType: "video/x-eris-fec", ClockRate: 90000}

// AudioCodec is the game's sound (package opus): stereo, 10 ms packets, with
// Opus's own loss recovery.
var AudioCodec = webrtc.RTPCodecCapability{
	MimeType:    webrtc.MimeTypeOpus,
	ClockRate:   48000,
	Channels:    2,
	SDPFmtpLine: "minptime=10;useinbandfec=1;stereo=1;sprop-stereo=1",
}

// Payload types for the streams.
const (
	PayloadVideo = 102
	PayloadCall  = 103
	PayloadFEC   = 120
	PayloadRTX   = 104 // re-sends of PayloadCall, for viewers
	PayloadAudio = 111
)

// Options say how this side connects.
type Options struct {
	// NetProfile, if set (see netsim.Parse), puts everything this side sends
	// through a simulated bad network.
	NetProfile string
	// UDPPort, if set, carries all WebRTC traffic on one UDP port, so a
	// router can forward it (the host).
	UDPPort int
	// PublicAddr, if set, is this machine's address on the internet (an IP
	// or a name), offered to the other side as well as the local ones. With
	// UDPPort forwarded on the router, a player anywhere can connect.
	PublicAddr string
	// Iface, if set, is the only network interface used. Otherwise virtual
	// ones (Docker, VPNs, bridges) are left out: they can't reach the other
	// side, and a VPN would route around the router's forwarding.
	Iface string
	// CallCodec also offers CallCodec (the host, for the direct road).
	CallCodec bool
}

// lanIP is the IPv4 address of iface, or of the first real network card.
func lanIP(iface string) (net.IP, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || (iface != "" && i.Name != iface) || (iface == "" && virtual(i.Name)) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				return n.IP.To4(), nil
			}
		}
	}
	return nil, fmt.Errorf("no network card with an IPv4 address (use -iface)")
}

// virtual reports interfaces that are never the way to the other machine.
func virtual(name string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr", "wg", "tun", "tap", "lo"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// NewAPI builds a WebRTC API with just our codecs and loss reports (RTCP
// sender and receiver reports), without re-sends. When opts.NetProfile is
// set, the returned Net has the simulated network's counters.
func NewAPI(o Options) (*webrtc.API, *netsim.Net, error) {
	n, err := Open(o)
	if err != nil {
		return nil, nil, err
	}
	se := n.se
	if err := offerPublic(&se, o.PublicAddr); err != nil {
		return nil, nil, err
	}
	api, err := build(o, se, false)
	return api, n.Sim, err
}

// Net is this side's network, opened once (its UDP port): APIs can be made
// on it again when its public address is learnt later.
type Net struct {
	o   Options
	se  webrtc.SettingEngine
	Sim *netsim.Net // the simulated network's counters (opts.NetProfile)
}

// Open opens the network o describes.
func Open(o Options) (*Net, error) {
	se, sim, err := settings(o)
	if err != nil {
		return nil, err
	}
	return &Net{o: o, se: se, Sim: sim}, nil
}

// APIs builds two APIs on the same network (the same UDP port): plain, as
// NewAPI (players: never wait for a re-send), and resend, for watchers of a
// share, whose lost packets are sent again when they ask (ViewerCodec).
// public, if known, is offered as this side's address too (PublicAddr).
func (n *Net) APIs(public string) (plain, resend *webrtc.API, err error) {
	se := n.se
	if err = offerPublic(&se, public); err != nil {
		return nil, nil, err
	}
	if plain, err = build(n.o, se, false); err != nil {
		return nil, nil, err
	}
	resend, err = build(n.o, se, true)
	return plain, resend, err
}

// Relay builds the API for one connection to someone we pass a share on to
// (package relay): a viewers' one that also has every arrival reported to e.
func (n *Net) Relay(public string, e interceptor.Factory) (*webrtc.API, error) {
	se := n.se
	if err := offerPublic(&se, public); err != nil {
		return nil, err
	}
	return build(n.o, se, true, e)
}

// Front builds the two APIs for a share that comes in through the relaying
// program: in, from the sharer or whoever passes it on to us (every arrival
// is reported back, which tells a relay when its upload fills up), and out,
// to our own app.
func (n *Net) Front(public string) (in, out *webrtc.API, err error) {
	if _, out, err = n.APIs(public); err != nil {
		return nil, nil, err
	}
	g, err := twcc.NewSenderInterceptor(twcc.SendInterval(50 * time.Millisecond))
	if err != nil {
		return nil, nil, err
	}
	in, err = n.Relay(public, g)
	return in, out, err
}

// NewAPIs opens the network and builds its two APIs.
func NewAPIs(o Options) (plain, resend *webrtc.API, sim *netsim.Net, err error) {
	n, err := Open(o)
	if err != nil {
		return nil, nil, nil, err
	}
	plain, resend, err = n.APIs(o.PublicAddr)
	return plain, resend, n.Sim, err
}

// offerPublic has addr (an IP or a name; "": none) offered as this side's.
func offerPublic(se *webrtc.SettingEngine, addr string) error {
	if addr != "" {
		ip := addr
		if net.ParseIP(ip) == nil {
			addrs, err := net.LookupHost(addr)
			if err != nil || len(addrs) == 0 {
				return fmt.Errorf("public address %q: %v", addr, err)
			}
			ip = addrs[0]
		}
		// Offered as an extra local address, so it keeps the forwarded port
		// (as a "server reflexive" one it would get a port of its own).
		if err := se.SetICEAddressRewriteRules(webrtc.ICEAddressRewriteRule{
			External: []string{ip}, AsCandidateType: webrtc.ICECandidateTypeHost, Mode: webrtc.ICEAddressRewriteAppend,
		}); err != nil {
			return err
		}
		log.Printf("offering public address %s (port forwarding needed on the router)", ip)
	}
	return nil
}

// build makes one API: our codecs, loss reports, and with resend the
// re-sending of lost packets (pion's NACK responder).
func build(o Options, se webrtc.SettingEngine, resend bool, more ...interceptor.Factory) (*webrtc.API, error) {
	m := &webrtc.MediaEngine{}
	codecs := []webrtc.RTPCodecParameters{
		{RTPCodecCapability: Codec, PayloadType: PayloadVideo},
		{RTPCodecCapability: FECCodec, PayloadType: PayloadFEC},
	}
	if o.CallCodec {
		cc := CallCodec
		if resend {
			cc = ViewerCodec
		}
		codecs = append(codecs, webrtc.RTPCodecParameters{RTPCodecCapability: cc, PayloadType: PayloadCall})
		if resend {
			codecs = append(codecs, webrtc.RTPCodecParameters{RTPCodecCapability: ViewerRTX, PayloadType: PayloadRTX})
		}
	}
	for _, c := range codecs {
		if err := m.RegisterCodec(c, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, err
		}
	}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: AudioCodec, PayloadType: PayloadAudio},
		webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	ir := &interceptor.Registry{}
	for _, e := range more { // first: next to the network, so it sees re-sent packets too
		m.RegisterFeedback(webrtc.RTCPFeedback{Type: webrtc.TypeRTCPFBTransportCC}, webrtc.RTPCodecTypeVideo)
		if err := m.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.TransportCCURI}, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, err
		}
		ir.Add(e)
	}
	if err := webrtc.ConfigureRTCPReports(ir); err != nil {
		return nil, err
	}
	if resend {
		r, err := nack.NewResponderInterceptor(nack.ResponderSize(ResendPackets))
		if err != nil {
			return nil, err
		}
		ir.Add(r)
	}
	return webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(ir), webrtc.WithSettingEngine(se)), nil
}

// settings: how this side uses the network (shared by NewAPIs' two APIs).
func settings(o Options) (webrtc.SettingEngine, *netsim.Net, error) {
	var se webrtc.SettingEngine
	var sim *netsim.Net
	var tnet transport.Net
	if o.NetProfile == "" {
		std, err := stdnet.NewNet()
		if err != nil {
			return se, nil, err
		}
		tnet = bufNet{std}
	} else {
		p, err := netsim.Parse(o.NetProfile)
		if err != nil {
			return se, nil, err
		}
		if sim, err = netsim.New(p); err != nil {
			return se, nil, err
		}
		sim.OnListen = GrowBuffers
		tnet = sim
		log.Printf("simulated network for what this side sends: %s", p)
	}
	se.SetNet(tnet)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetInterfaceFilter(func(name string) bool {
		if o.Iface != "" {
			return name == o.Iface
		}
		return !virtual(name)
	})
	if o.UDPPort != 0 {
		// Bound to the real network card's address: bound to all, the port
		// would also be offered on Docker and VPN addresses.
		ip, err := lanIP(o.Iface)
		if err != nil {
			return se, nil, err
		}
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: o.UDPPort})
		if err != nil {
			return se, nil, fmt.Errorf("UDP port %d: %w", o.UDPPort, err)
		}
		GrowBuffers(c)
		log.Printf("WebRTC on UDP %s:%d", ip, o.UDPPort)
		var pc net.PacketConn = c
		if sim != nil {
			pc = sim.Wrap(c)
		}
		se.SetICEUDPMux(ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: pc, Net: tnet}))
	}
	return se, sim, nil
}

// ICEServers turns an optional STUN URL into a server list.
func ICEServers(stun string) []webrtc.ICEServer {
	if stun == "" {
		return nil
	}
	return []webrtc.ICEServer{{URLs: []string{stun}}}
}

// Offer is what the player POSTs to the host.
type Offer struct {
	SDP string `json:"sdp"`
}

// Answer is the host's reply.
type Answer struct {
	SDP    string `json:"sdp"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	FPS    int    `json:"fps"`
}

// Feedback is the player's report to the host, ten times a second, on the
// "report" data channel. It drives auto-quality (package rate).
type Feedback struct {
	Seq      uint32 `json:"seq"`
	SpanNs   int64  `json:"span"`   // time this report covers
	Bytes    int64  `json:"bytes"`  // video and recovery packets that arrived in it
	Frames   int    `json:"frames"` // frames that arrived in it
	Lost     int    `json:"lost"`   // frames given up on in it
	BehindNs int64  `json:"behind"` // median frame delay beyond the best since joining
	MaxNs    int64  `json:"max"`    // worst frame delay beyond the best
	GapNs    int64  `json:"gap"`    // longest time with no packet at all (a stall, not a slow link)
	LinkKbps int64  `json:"link"`   // link speed read off how spread out frames arrive (package pace); 0 = unknown
	EarlyN   int64  `json:"early"`  // lost video packets in the first half of their frames (pace.Tail)
	LateN    int64  `json:"late"`   // ...and in the second half
	// The player's own load, so a slow player isn't mistaken for a slow network.
	DecodeUs int64 `json:"dec"`     // median time to decode a frame
	Busy     int   `json:"busy"`    // per mille of the time decoding or drawing kept it busy (the busier of the two)
	Skipped  int   `json:"skipped"` // frames thrown away to catch up after decoding fell behind
	HWPct    int   `json:"hw"`      // share of frames the graphics card decoded, percent (-1 = none decoded)
	Width    int   `json:"w"`       // size of the pictures it's getting
	Height   int   `json:"h"`
}
