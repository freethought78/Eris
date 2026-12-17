package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// padReader reads the controllers' input devices (/dev/input/event*) by the
// names of their controls (the kernel's codes: BTN_SOUTH is A, ABS_X the
// left stick...), with each axis's own range, leaving out Eris's own
// virtual controller. It used to read the joystick devices (js*) by
// position, assuming every pad lists its controls in the Xbox order; a pad
// that doesn't (danny's GameSir T7 on Linux Mint, 2026-12-16: two extra
// buttons, C and Z, and its right stick and triggers on other axes) came
// through with Y as LB, Select as R3, a trigger as the right stick and,
// at rest, half a trigger held and the right stick up. Two axis layouts:
// Xbox's (xpad: right stick RX/RY, triggers Z/RZ) and the common other one
// (right stick Z/RZ, triggers brake/gas). The one reported is the one used
// last (a PC can have several plugged in).
type padReader struct {
	mu     sync.Mutex
	devs   map[string]*jsDev
	active string
}

type jsDev struct {
	name string
	st   padState
	lay  layout
}

// layout: which axis code is which control, and each axis's range.
type layout struct {
	lx, ly, rx, ry, lt, rt uint16 // axis codes (noAxis: none)
	min, max               map[uint16]int32
	digitalLT, digitalRT   bool // triggers only as buttons (BTN_TL2, BTN_TR2)
}

const noAxis = 0xffff

const (
	evKey, evAbs                                = 1, 3
	absX, absY, absZ, absRX, absRY, absRZ       = 0x00, 0x01, 0x02, 0x03, 0x04, 0x05
	absGas, absBrake, absHat0X, absHat0Y        = 0x09, 0x0a, 0x10, 0x11
	btnSouth, btnEast, btnC, btnNorth, btnWest  = 0x130, 0x131, 0x132, 0x133, 0x134
	btnTL, btnTR, btnTL2, btnTR2                = 0x136, 0x137, 0x138, 0x139
	btnSelect, btnStart, btnMode, btnThumbL     = 0x13a, 0x13b, 0x13c, 0x13d
	btnThumbR, btnDpadUp, btnDpadDown           = 0x13e, 0x220, 0x221
	btnDpadLeft, btnDpadRight, btnJoystickFirst = 0x222, 0x223, 0x120
	btnGamepadFirst, btnGamepadLast             = 0x130, 0x13e
)

// The buttons by their names (xpad gives the Xbox X button BTN_NORTH, Y BTN_WEST).
var buttonBits = map[uint16]uint16{
	btnSouth: bA, btnEast: bB, btnNorth: bX, btnWest: bY, btnTL: bLB, btnTR: bRB,
	btnSelect: bBack, btnStart: bStart, btnMode: bGuide, btnThumbL: bLS, btnThumbR: bRS,
	btnDpadUp: bUp, btnDpadDown: bDown, btnDpadLeft: bLeft, btnDpadRight: bRight,
}

func newPadReader() *padReader {
	r := &padReader{devs: map[string]*jsDev{}}
	go r.watch()
	return r
}

func (r *padReader) read() (padState, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.devs[r.active]
	if d == nil {
		for _, x := range r.devs { // none used yet: any
			d = x
			break
		}
	}
	if d == nil {
		return padState{}, "", false
	}
	return d.st, d.name, true
}

func (r *padReader) watch() {
	for {
		paths, _ := filepath.Glob("/dev/input/event*")
		for _, p := range paths {
			r.mu.Lock()
			_, have := r.devs[p]
			r.mu.Unlock()
			if have {
				continue
			}
			f, err := os.Open(p)
			if err != nil {
				continue // not ours to read (a keyboard, say), or no permission
			}
			name, lay, st, ok := probe(f)
			if !ok || strings.Contains(name, "Eris Pad") { // not a controller, or the host's own virtual one
				f.Close()
				continue
			}
			r.mu.Lock()
			r.devs[p] = &jsDev{name: name, st: st, lay: lay}
			r.mu.Unlock()
			go func(p string, f *os.File) {
				r.readDev(p, f)
				f.Close()
				r.mu.Lock()
				delete(r.devs, p)
				if r.active == p {
					r.active = ""
				}
				r.mu.Unlock()
			}(p, f)
		}
		time.Sleep(time.Second) // controllers plugged in later
	}
}

func ioctl(f *os.File, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func eviocRead(nr, size uintptr) uintptr { return 2<<30 | size<<16 | 'E'<<8 | nr }

func hasBit(bits []byte, n int) bool { return n/8 < len(bits) && bits[n/8]&(1<<(n%8)) != 0 }

// probe: is it a controller (gamepad or joystick buttons, and a left
// stick)? Then its name, axis layout and current state.
func probe(f *os.File) (string, layout, padState, bool) {
	keys := make([]byte, 0x300/8)
	abs := make([]byte, 0x40/8)
	if ioctl(f, eviocRead(0x20+evKey, uintptr(len(keys))), unsafe.Pointer(&keys[0])) != nil ||
		ioctl(f, eviocRead(0x20+evAbs, uintptr(len(abs))), unsafe.Pointer(&abs[0])) != nil {
		return "", layout{}, padState{}, false
	}
	pad := false
	for k := btnJoystickFirst; k <= btnGamepadLast; k++ {
		if hasBit(keys, k) {
			pad = true
			break
		}
	}
	if !pad || !hasBit(abs, absX) || !hasBit(abs, absY) {
		return "", layout{}, padState{}, false
	}
	nameBuf := make([]byte, 256)
	_ = ioctl(f, eviocRead(0x06, uintptr(len(nameBuf))), unsafe.Pointer(&nameBuf[0]))
	name := strings.TrimRight(string(nameBuf), "\x00")
	has := func(c uint16) bool { return hasBit(abs, int(c)) }
	lay := makeLayout(has)
	lay.digitalLT, lay.digitalRT = lay.lt == noAxis && hasBit(keys, btnTL2), lay.rt == noAxis && hasBit(keys, btnTR2)
	var st padState
	for _, c := range []uint16{lay.lx, lay.ly, lay.rx, lay.ry, lay.lt, lay.rt, absHat0X, absHat0Y} {
		if c == noAxis || !has(c) {
			continue
		}
		var info [6]int32 // value, minimum, maximum, fuzz, flat, resolution
		if ioctl(f, eviocRead(0x40+uintptr(c), 24), unsafe.Pointer(&info[0])) == nil {
			lay.min[c], lay.max[c] = info[1], info[2]
			lay.apply(&st, c, info[0])
		}
	}
	return name, lay, st, true
}

// makeLayout: which axis is which control, from the axes the pad has.
func makeLayout(has func(uint16) bool) layout {
	l := layout{lx: absX, ly: absY, rx: noAxis, ry: noAxis, lt: noAxis, rt: noAxis, min: map[uint16]int32{}, max: map[uint16]int32{}}
	pick := func(cs ...uint16) uint16 {
		for _, c := range cs {
			if has(c) {
				return c
			}
		}
		return noAxis
	}
	if has(absRX) && has(absRY) { // Xbox's (xpad): right stick RX/RY, triggers Z/RZ
		l.rx, l.ry = absRX, absRY
		l.lt, l.rt = pick(absZ, absBrake), pick(absRZ, absGas)
	} else { // the other common one: right stick Z/RZ, triggers brake/gas
		l.rx, l.ry = pick(absZ), pick(absRZ)
		l.lt, l.rt = pick(absBrake), pick(absGas)
	}
	return l
}

// apply puts one axis's value in the state, scaled from its own range.
func (l *layout) apply(s *padState, code uint16, v int32) {
	lo, hi := l.min[code], l.max[code]
	if hi <= lo {
		lo, hi = -32768, 32767
	}
	stick := func() int16 { return int16(int64(v-lo)*65535/int64(hi-lo) - 32768) }
	trig := func() uint8 { return uint8(max(0, min(255, int64(v-lo)*255/int64(hi-lo)))) }
	switch code {
	case l.lx:
		s.LX = stick()
	case l.ly:
		s.LY = stick()
	case l.rx:
		s.RX = stick()
	case l.ry:
		s.RY = stick()
	case l.lt:
		s.LT = trig()
	case l.rt:
		s.RT = trig()
	case absHat0X:
		s.Buttons &^= bLeft | bRight
		if v < 0 {
			s.Buttons |= bLeft
		} else if v > 0 {
			s.Buttons |= bRight
		}
	case absHat0Y:
		s.Buttons &^= bUp | bDown
		if v < 0 {
			s.Buttons |= bUp
		} else if v > 0 {
			s.Buttons |= bDown
		}
	}
}

// event applies one input event; it says whether it was a use (a button
// pressed, a stick off its middle, a trigger in).
func (d *jsDev) event(typ, code uint16, v int32) bool {
	s := &d.st
	switch typ {
	case evKey:
		if bit, ok := buttonBits[code]; ok {
			if v != 0 {
				s.Buttons |= bit
			} else {
				s.Buttons &^= bit
			}
			return v != 0
		}
		if code == btnTL2 && d.lay.digitalLT || code == btnTR2 && d.lay.digitalRT {
			t := uint8(0)
			if v != 0 {
				t = 255
			}
			if code == btnTL2 {
				s.LT = t
			} else {
				s.RT = t
			}
			return v != 0
		}
	case evAbs:
		d.lay.apply(s, code, v)
		switch code {
		case d.lay.lt:
			return s.LT > 40
		case d.lay.rt:
			return s.RT > 40
		case d.lay.lx:
			return s.LX < -8000 || s.LX > 8000
		case d.lay.ly:
			return s.LY < -8000 || s.LY > 8000
		case d.lay.rx:
			return s.RX < -8000 || s.RX > 8000
		case d.lay.ry:
			return s.RY < -8000 || s.RY > 8000
		case absHat0X, absHat0Y:
			return v != 0
		}
	}
	return false
}

func (r *padReader) readDev(p string, f *os.File) {
	var ev [24]byte // struct input_event: time (16), type u16, code u16, value s32
	for {
		if _, err := f.Read(ev[:]); err != nil {
			return
		}
		typ := binary.LittleEndian.Uint16(ev[16:])
		code := binary.LittleEndian.Uint16(ev[18:])
		v := int32(binary.LittleEndian.Uint32(ev[20:]))
		r.mu.Lock()
		d := r.devs[p]
		if d == nil {
			r.mu.Unlock()
			return
		}
		if d.event(typ, code, v) {
			r.active = p
		}
		r.mu.Unlock()
	}
}
