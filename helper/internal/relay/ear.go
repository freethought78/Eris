package relay

// How long what we send takes to arrive, packet by packet: a watcher's app
// reports when each one came (transport-wide congestion control, which every
// browser speaks). Only the change matters, not the time itself (the clocks
// differ): when packets begin to take longer than they usually do, they are
// waiting somewhere, and when that's so for everyone we send to, it's our own
// upload that's full. It shows within a few milliseconds, long before
// anything is lost.

import (
	"math"
	"sort"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

const twccURI = "http://www.ietf.org/id/draft-holmer-rmcat-transport-wide-cc-extensions-01"

type ear struct {
	interceptor.NoOp

	mu     sync.Mutex
	seq    uint16
	sentAt [4096]time.Time
	sentID [4096]uint16
	start  time.Time
	recent []sample // every packet of the last moment
	usual  []sample // the middle one of each moment, for the last seconds
	refHi  int64    // the reports' clock, unwrapped
	refLo  uint32
	hasRef bool
	heard  time.Time
	alone  time.Time // since when we send without hearing anything back
	said   int       // ...and how many packets
}

type sample struct {
	at time.Time // when we heard of it
	ms float64   // arrival minus sending (any origin)
}

func newEar() *ear { return &ear{start: time.Now()} }

// NewInterceptor: one connection's (interceptor.Factory).
func (e *ear) NewInterceptor(string) (interceptor.Interceptor, error) { return e, nil }

// BindLocalStream numbers every packet and notes when it left.
func (e *ear) BindLocalStream(info *interceptor.StreamInfo, w interceptor.RTPWriter) interceptor.RTPWriter {
	id := uint8(0)
	for _, x := range info.RTPHeaderExtensions {
		if x.URI == twccURI {
			id = uint8(x.ID)
		}
	}
	if id == 0 {
		return w
	}
	return interceptor.RTPWriterFunc(func(h *rtp.Header, b []byte, a interceptor.Attributes) (int, error) {
		e.mu.Lock()
		n := e.seq
		e.seq++
		e.sentID[n%4096], e.sentAt[n%4096] = n, time.Now()
		if e.said++; e.said == 1 {
			e.alone = time.Now()
		}
		e.mu.Unlock()
		x, err := (&rtp.TransportCCExtension{TransportSequence: n}).Marshal()
		if err != nil {
			return 0, err
		}
		if err := h.SetExtension(id, x); err != nil {
			return 0, err
		}
		return w.Write(h, b, a)
	})
}

// take reads a report of arrivals.
func (e *ear) take(r *rtcp.TransportLayerCC) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	e.heard, e.said = now, 0
	// The report's time counts 64 ms steps in 24 bits.
	if e.hasRef {
		d := int32(r.ReferenceTime<<8-e.refLo<<8) >> 8
		e.refHi += int64(d)
	}
	e.refLo, e.hasRef = r.ReferenceTime, true
	at := float64(e.refHi) * 64 // ms, their clock
	seq, di := r.BaseSequenceNumber, 0
	one := func(sym uint16) {
		if sym == rtcp.TypeTCCPacketReceivedSmallDelta || sym == rtcp.TypeTCCPacketReceivedLargeDelta {
			if di < len(r.RecvDeltas) {
				at += float64(r.RecvDeltas[di].Delta) / 1000
				di++
				if e.sentID[seq%4096] == seq && !e.sentAt[seq%4096].IsZero() {
					e.add(now, at-float64(e.sentAt[seq%4096].Sub(e.start))/1e6)
				}
			}
		}
		seq++
	}
	left := int(r.PacketStatusCount)
	for _, c := range r.PacketChunks {
		switch c := c.(type) {
		case *rtcp.RunLengthChunk:
			for i := 0; i < int(c.RunLength) && left > 0; i++ {
				one(c.PacketStatusSymbol)
				left--
			}
		case *rtcp.StatusVectorChunk:
			for _, s := range c.SymbolList {
				if left == 0 {
					break
				}
				one(s)
				left--
			}
		}
	}
	e.recent = since(e.recent, now.Add(-80*time.Millisecond))
	e.usual = append(since(e.usual, now.Add(-10*time.Second)), sample{now, middle(e.recent)})
}

// gone: they've had plenty sent and said nothing for a while (reports come
// several times a second): their PC or line went without a word.
func (e *ear) gone() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.heard.IsZero() && e.said > 30 && time.Since(e.alone) > goneAfter
}

func (e *ear) add(now time.Time, ms float64) { e.recent = append(e.recent, sample{now, ms}) }

func since(xs []sample, t time.Time) []sample {
	i := 0
	for i < len(xs) && xs[i].at.Before(t) {
		i++
	}
	return xs[i:]
}

func middle(xs []sample) float64 {
	if len(xs) == 0 {
		return 0
	}
	v := make([]float64, len(xs))
	for i, x := range xs {
		v[i] = x.ms
	}
	sort.Float64s(v)
	return v[len(v)/2]
}

// waiting: how much longer packets take now than they usually did over the
// last seconds, in ms: the middle one of this moment's against the middle of
// all moments, so a shaky line (Wi-Fi), whose packets always come a little
// early or late, doesn't look full. What such a line usually strays by, twice
// over, is taken off as well. ok is false without fresh news.
func (e *ear) waiting() (ms float64, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.recent) < 5 || len(e.usual) < 3 || time.Since(e.heard) > 600*time.Millisecond {
		return 0, false
	}
	mid := middle(e.usual)
	stray := make([]sample, len(e.usual))
	for i, x := range e.usual {
		stray[i].ms = math.Abs(x.ms - mid)
	}
	return middle(e.recent) - mid - 2*middle(stray), true
}
