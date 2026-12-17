package main

import (
	"fmt"
	"runtime"

	"github.com/veandco/go-sdl2/sdl"
)

// padReader reads a player's controller through SDL's game controller
// support (the same as the player's game window, ptrecv): Xbox controllers
// through XInput as before, and, with SDL's own database of controller
// layouts, the others too, in whatever mode they're in: GameSir and other
// pads in DirectInput or Android mode, PlayStation and Switch controllers.
// Before, only XInput was read here, and a pad in another mode fell back to
// the browser's raw reading, with its buttons and axes in the wrong places
// (a GameSir, 2026-12-16). The one used last is read, or the first.
type padReader struct {
	ok   bool
	pads map[sdl.JoystickID]*sdl.GameController
	last map[sdl.JoystickID]padState
	used sdl.JoystickID
}

const erisPadVersion = 0x0e15 // our own virtual pad (a host on this PC): never read as a player's

func newPadReader() *padReader {
	runtime.LockOSThread() // SDL is used from this one thread
	r := &padReader{pads: map[sdl.JoystickID]*sdl.GameController{}, last: map[sdl.JoystickID]padState{}, used: -1}
	sdl.SetHint(sdl.HINT_JOYSTICK_ALLOW_BACKGROUND_EVENTS, "1") // no window of our own: read it anyway
	if err := sdl.Init(sdl.INIT_GAMECONTROLLER | sdl.INIT_JOYSTICK | sdl.INIT_EVENTS); err != nil {
		return r
	}
	r.ok = true
	for i := 0; i < sdl.NumJoysticks(); i++ {
		r.open(i)
	}
	return r
}

func (r *padReader) open(i int) {
	if !sdl.IsGameController(i) || sdl.JoystickGetDeviceProductVersion(i) == erisPadVersion {
		return // no known layout (it can't be read right), or our own virtual pad
	}
	if gc := sdl.GameControllerOpen(i); gc != nil {
		r.pads[gc.Joystick().InstanceID()] = gc
	}
}

func (r *padReader) read() (padState, string, bool) {
	if !r.ok {
		return padState{}, "", false
	}
	for e := sdl.PollEvent(); e != nil; e = sdl.PollEvent() {
		switch e := e.(type) {
		case *sdl.ControllerDeviceEvent:
			switch e.Type {
			case sdl.CONTROLLERDEVICEADDED:
				r.open(int(e.Which))
			case sdl.CONTROLLERDEVICEREMOVED:
				if gc := r.pads[e.Which]; gc != nil {
					gc.Close()
					delete(r.pads, e.Which)
					delete(r.last, e.Which)
				}
			}
		}
	}
	sdl.GameControllerUpdate()
	var first sdl.JoystickID = -1
	for id, gc := range r.pads {
		s := stateOf(gc)
		if old, seen := r.last[id]; seen && old != s {
			r.used = id // used just now
		}
		r.last[id] = s
		if first < 0 || id < first {
			first = id
		}
	}
	id := r.used
	if r.pads[id] == nil {
		id = first
	}
	gc := r.pads[id]
	if gc == nil {
		return padState{}, "", false
	}
	return r.last[id], fmt.Sprintf("%s (SDL)", gc.Name()), true
}

func stateOf(gc *sdl.GameController) padState {
	var s padState
	for _, m := range []struct {
		b   sdl.GameControllerButton
		bit uint16
	}{{sdl.CONTROLLER_BUTTON_A, bA}, {sdl.CONTROLLER_BUTTON_B, bB}, {sdl.CONTROLLER_BUTTON_X, bX}, {sdl.CONTROLLER_BUTTON_Y, bY},
		{sdl.CONTROLLER_BUTTON_LEFTSHOULDER, bLB}, {sdl.CONTROLLER_BUTTON_RIGHTSHOULDER, bRB}, {sdl.CONTROLLER_BUTTON_BACK, bBack},
		{sdl.CONTROLLER_BUTTON_START, bStart}, {sdl.CONTROLLER_BUTTON_GUIDE, bGuide}, {sdl.CONTROLLER_BUTTON_LEFTSTICK, bLS},
		{sdl.CONTROLLER_BUTTON_RIGHTSTICK, bRS}, {sdl.CONTROLLER_BUTTON_DPAD_UP, bUp}, {sdl.CONTROLLER_BUTTON_DPAD_DOWN, bDown},
		{sdl.CONTROLLER_BUTTON_DPAD_LEFT, bLeft}, {sdl.CONTROLLER_BUTTON_DPAD_RIGHT, bRight}} {
		if gc.Button(m.b) != 0 {
			s.Buttons |= m.bit
		}
	}
	// SDL's sticks already have down and right positive, as padState wants.
	s.LX, s.LY = gc.Axis(sdl.CONTROLLER_AXIS_LEFTX), gc.Axis(sdl.CONTROLLER_AXIS_LEFTY)
	s.RX, s.RY = gc.Axis(sdl.CONTROLLER_AXIS_RIGHTX), gc.Axis(sdl.CONTROLLER_AXIS_RIGHTY)
	s.LT, s.RT = trig(gc.Axis(sdl.CONTROLLER_AXIS_TRIGGERLEFT)), trig(gc.Axis(sdl.CONTROLLER_AXIS_TRIGGERRIGHT))
	return s
}

// trig: SDL's 0..32767 trigger as 0..255.
func trig(v int16) uint8 {
	if v <= 0 {
		return 0
	}
	return uint8(int(v) * 255 / 32767)
}
