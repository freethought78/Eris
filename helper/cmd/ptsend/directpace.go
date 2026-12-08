package main

// Frames to direct watchers and players are paced: each frame's packets
// leave spread out at the speed the first watcher's line test measured
// (upfront.go), not back to back at the network card's speed. A home upload
// with little buffer (a cable modem, a policer) drops the end of such a
// burst, and with it whatever else leaves the house in that moment: on
// 2026-12-08 the sharer's pings to the Eris server were lost in the very
// seconds a watcher's picture froze, and every line test from that PC, to
// any watcher, topped out at the same 22 Mbps. Pacing at the line's own
// speed costs no delay: the line can't deliver a frame any faster (package
// pace). One pacer for everyone: they all share this PC's upload.

import (
	"runtime"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4/pkg/media"

	"github.com/freethought78/eris/helper/internal/pace"
)

// directMTU is what pion's sample tracks use, kept for the paced ones.
const directMTU = 1200

type directFrame struct {
	pkts []*rtp.Packet
	to   []*lkDirect
	kbps float64 // 0: all at once
}

type directPacer struct {
	pkt rtp.Packetizer
	q   chan directFrame
}

func newDirectPacer() *directPacer {
	d := &directPacer{
		pkt: rtp.NewPacketizer(directMTU, 0, 0, &codecs.H264Payloader{}, rtp.NewRandomSequencer(), 90000),
		q:   make(chan directFrame, 8),
	}
	go d.run()
	return d
}

// send packetizes a frame and queues it for everyone in to. The tracks put
// in each connection's own payload type and SSRC.
func (d *directPacer) send(s media.Sample, to []*lkDirect, kbps float64) {
	pkts := d.pkt.Packetize(s.Data, uint32(s.Duration.Seconds()*90000))
	if len(pkts) == 0 || len(to) == 0 {
		return
	}
	d.q <- directFrame{pkts: pkts, to: to, kbps: kbps}
}

// run writes the frames out in order, on its own thread (pace.Sleep blocks
// it). Packet by packet, each going to everyone before the next, so a frame
// takes the same time for all. A frame that finds more waiting behind it
// goes all at once: pacing never builds up a delay of its own.
func (d *directPacer) run() {
	runtime.LockOSThread()
	for f := range d.q {
		kbps := f.kbps
		if len(d.q) > 0 {
			kbps = 0
		}
		start, bits := time.Now(), 0.0
		for _, pk := range f.pkts {
			size := pk.MarshalSize() + pace.Overhead
			for _, c := range f.to {
				if kbps > 0 {
					due := start.Add(time.Duration(bits / kbps * float64(time.Millisecond)))
					if wait := time.Until(due); wait > pace.MinSleep {
						pace.Sleep(wait)
					}
				}
				_ = c.video.WriteRTP(pk)
				bits += float64(size * 8)
			}
		}
	}
}

// directPaceKbps is the pacing rate for n direct connections at streamKbps
// each: the tested line, never under 1.1 times what they all take (a test
// that read low can't make frames take longer to send than they take to
// come). 0: no pacing (no test, or -pace off).
func directPaceKbps(lineKbps float64, streamKbps, n int) float64 {
	if lineKbps <= 0 || *paceMode == "off" {
		return 0
	}
	return max(lineKbps, 1.1*float64(streamKbps*n))
}
