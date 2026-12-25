package avenc

import (
	"errors"
	"log"
	"sync/atomic"
	"time"
)

// Keyframes (DESIGN.md 16.68). A keyframe is a whole new picture and takes many times the data of the ones around
// it. Held to the size of an ordinary one it comes out coarse and sharpens over the next pictures: a pulse. So:
//   - it gets the room it needs (roomy: an eighth of a second's data) while nobody plays with a controller; with a
//     player every picture stays the same size, as a big one would add delay;
//   - none come by the clock, only when asked for: someone joins, or a picture was lost.
//
// An encoder that can't be tried here might not make one when asked. Then nobody new would see a picture, so that
// is checked (keys.after), and such an encoder goes back to keyframes by the clock.

// byClock: this PC's encoder doesn't make a keyframe when asked, so it makes them regularly.
var byClock atomic.Bool

var errNoKeyframe = errors.New("the encoder didn't make a keyframe when asked: from now on it makes them regularly")

const (
	keyApart = 300 * time.Millisecond // with room, at least this far apart (as WebRTC's own senders do)
	keyWait  = 30                     // pictures to wait for one that was asked for
)

type keys struct {
	want    atomic.Bool
	roomy   bool
	last    time.Time // the last one
	waiting int       // pictures since one was asked for, 0 = none is awaited
	failed  bool
}

// ask says whether the next picture is to be a keyframe.
func (k *keys) ask(now time.Time) bool {
	if !k.want.Load() || k.roomy && now.Sub(k.last) < keyApart {
		return false
	}
	k.want.Store(false)
	if k.waiting == 0 {
		k.waiting = 1
	}
	return true
}

// after takes note of a picture that came out.
func (k *keys) after(key bool, now time.Time) {
	switch {
	case key:
		k.last, k.waiting = now, 0
	case k.waiting > 0:
		if k.waiting++; k.waiting > keyWait && !byClock.Load() {
			log.Printf("encoder: %v", errNoKeyframe)
			byClock.Store(true)
			k.failed = true // the next Grab says so, and the capture is opened again
		}
	}
}
