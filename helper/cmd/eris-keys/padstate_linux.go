package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// padReader reads the joystick devices (/dev/input/js*), leaving out Eris's
// own virtual controller, in the Xbox layout Linux gives Xbox and most
// other controllers (xpad): buttons A B X Y LB RB Back Start Guide LS RS;
// axes LX LY LT RX RY RT, then the d-pad as two axes. The one reported is
// the one used last (a PC can have several plugged in).
type padReader struct {
	mu     sync.Mutex
	devs   map[string]*jsDev
	active string
}

type jsDev struct {
	name string
	st   padState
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
		paths, _ := filepath.Glob("/dev/input/js*")
		for _, p := range paths {
			r.mu.Lock()
			_, have := r.devs[p]
			r.mu.Unlock()
			if have {
				continue
			}
			b, _ := os.ReadFile(filepath.Join("/sys/class/input", filepath.Base(p), "device", "name"))
			name := strings.TrimSpace(string(b))
			if strings.Contains(name, "Eris Pad") {
				continue // the host's own virtual controller
			}
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			r.mu.Lock()
			r.devs[p] = &jsDev{name: name}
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

var jsButtons = []uint16{bA, bB, bX, bY, bLB, bRB, bBack, bStart, bGuide, bLS, bRS}

func (r *padReader) readDev(p string, f *os.File) {
	var ev [8]byte // js_event: time u32, value s16, type u8, number u8
	for {
		if _, err := f.Read(ev[:]); err != nil {
			return
		}
		v := int16(binary.LittleEndian.Uint16(ev[4:6]))
		initial := ev[6]&0x80 != 0 // the state reported on opening, not a use
		typ, n := ev[6]&^0x80, int(ev[7])
		r.mu.Lock()
		d := r.devs[p]
		if d == nil {
			r.mu.Unlock()
			return
		}
		s := &d.st
		used := false
		switch typ {
		case 1: // button
			if n < len(jsButtons) {
				if v != 0 {
					s.Buttons |= jsButtons[n]
					used = true
				} else {
					s.Buttons &^= jsButtons[n]
				}
			}
		case 2: // axis
			trig := uint8((int(v) + 32768) * 255 / 65535)
			switch n {
			case 0:
				s.LX = v
			case 1:
				s.LY = v
			case 2:
				s.LT = trig
			case 3:
				s.RX = v
			case 4:
				s.RY = v
			case 5:
				s.RT = trig
			case 6:
				s.Buttons &^= bLeft | bRight
				if v < -16000 {
					s.Buttons |= bLeft
				} else if v > 16000 {
					s.Buttons |= bRight
				}
			case 7:
				s.Buttons &^= bUp | bDown
				if v < -16000 {
					s.Buttons |= bUp
				} else if v > 16000 {
					s.Buttons |= bDown
				}
			}
			used = (n == 2 || n == 5) && trig > 40 || (n != 2 && n != 5) && (v < -8000 || v > 8000)
		}
		if used && !initial {
			r.active = p
		}
		r.mu.Unlock()
	}
}
