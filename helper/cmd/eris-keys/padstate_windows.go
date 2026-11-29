package main

import (
	"fmt"
	"unsafe"
)

// padReader reads the XInput controllers (Xbox controllers, and others
// through Steam or DS4Windows): the one used last (its packet number
// changed), or the first connected.
type padReader struct {
	slot int
	pkt  [4]uint32
}

func newPadReader() *padReader { return &padReader{slot: -1} }

const (
	xUp, xDown, xLeft, xRight = 0x1, 0x2, 0x4, 0x8
	xStart, xBack, xLS, xRS   = 0x10, 0x20, 0x40, 0x80
	xLB, xRB                  = 0x100, 0x200
	xA, xB, xX, xY            = 0x1000, 0x2000, 0x4000, 0x8000
)

func (r *padReader) read() (padState, string, bool) {
	if xinputGetState.Find() != nil {
		return padState{}, "", false
	}
	var states [4][16]byte // XINPUT_STATE: packet number, then XINPUT_GAMEPAD
	first := -1
	for i := 0; i < 4; i++ {
		if res, _, _ := xinputGetState.Call(uintptr(i), uintptr(unsafe.Pointer(&states[i][0]))); res != 0 {
			r.pkt[i] = 0
			if r.slot == i {
				r.slot = -1
			}
			continue
		}
		if first < 0 {
			first = i
		}
		n := *(*uint32)(unsafe.Pointer(&states[i][0]))
		if r.pkt[i] != 0 && n != r.pkt[i] {
			r.slot = i // used just now
		}
		r.pkt[i] = n
	}
	i := r.slot
	if i < 0 {
		i = first
	}
	if i < 0 {
		return padState{}, "", false
	}
	st := states[i]
	w := *(*uint16)(unsafe.Pointer(&st[4]))
	var s padState
	for _, m := range [][2]uint16{{xA, bA}, {xB, bB}, {xX, bX}, {xY, bY}, {xLB, bLB}, {xRB, bRB}, {xBack, bBack},
		{xStart, bStart}, {xLS, bLS}, {xRS, bRS}, {xUp, bUp}, {xDown, bDown}, {xLeft, bLeft}, {xRight, bRight}} {
		if w&m[0] != 0 {
			s.Buttons |= m[1]
		}
	}
	s.LT, s.RT = st[6], st[7]
	s.LX = *(*int16)(unsafe.Pointer(&st[8]))
	s.LY = flip(*(*int16)(unsafe.Pointer(&st[10]))) // XInput: up is positive
	s.RX = *(*int16)(unsafe.Pointer(&st[12]))
	s.RY = flip(*(*int16)(unsafe.Pointer(&st[14])))
	return s, fmt.Sprintf("XInput controller %d", i+1), true
}

func flip(v int16) int16 {
	if v == -32768 {
		return 32767
	}
	return -v
}
