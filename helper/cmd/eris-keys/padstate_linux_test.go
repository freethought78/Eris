package main

import "testing"

// Controls are read by their names, in both axis layouts: Xbox's (xpad),
// and the other common one, the GameSir T7's on Linux (two extra buttons,
// right stick on Z/RZ, triggers on brake/gas), which reading by position
// got wrong (2026-12-16).
func TestPadLayouts(t *testing.T) {
	gamesir := map[uint16]bool{absX: true, absY: true, absZ: true, absRZ: true, absGas: true, absBrake: true, absHat0X: true, absHat0Y: true}
	d := &jsDev{lay: makeLayout(func(c uint16) bool { return gamesir[c] })}
	for _, c := range []uint16{absX, absY, absZ, absRZ} {
		d.lay.min[c], d.lay.max[c] = 0, 255 // an 8-bit pad: sticks 0..255, middle 128
	}
	for _, c := range []uint16{absGas, absBrake} {
		d.lay.min[c], d.lay.max[c] = 0, 255
	}
	// At rest: sticks in the middle, triggers out: nothing held, nothing up.
	for _, c := range []uint16{absX, absY, absZ, absRZ} {
		d.event(evAbs, c, 128)
	}
	d.event(evAbs, absGas, 0)
	d.event(evAbs, absBrake, 0)
	if s := d.st; s.LT != 0 || s.RT != 0 || s.Buttons != 0 || abs16(s.LX) > 300 || abs16(s.RY) > 300 {
		t.Fatalf("at rest: %+v", s)
	}
	// Y is Y (not LB), Select is Back (not R3), Start is Start.
	for _, c := range []uint16{btnWest, btnSelect, btnStart} {
		d.event(evKey, c, 1)
	}
	if d.st.Buttons != bY|bBack|bStart {
		t.Fatalf("buttons %016b", d.st.Buttons)
	}
	// The left trigger is LT, the right one RT; the right stick is Z/RZ.
	if !d.event(evAbs, absBrake, 255) || d.st.LT != 255 || d.st.RT != 0 {
		t.Fatalf("left trigger: %+v", d.st)
	}
	d.event(evAbs, absRZ, 0) // right stick up
	if d.st.RY != -32768 || d.st.LT != 255 {
		t.Fatalf("right stick: %+v", d.st)
	}

	// Xbox's layout (xpad): right stick RX/RY, triggers Z/RZ.
	xbox := map[uint16]bool{absX: true, absY: true, absZ: true, absRX: true, absRY: true, absRZ: true}
	x := &jsDev{lay: makeLayout(func(c uint16) bool { return xbox[c] })}
	x.lay.min[absZ], x.lay.max[absZ] = 0, 1023
	x.lay.min[absRY], x.lay.max[absRY] = -32768, 32767
	x.event(evAbs, absZ, 1023)
	x.event(evAbs, absRY, 32767)
	if x.st.LT != 255 || x.st.RY != 32767 || x.st.RT != 0 {
		t.Fatalf("xbox: %+v", x.st)
	}
}

func abs16(v int16) int {
	if v < 0 {
		return -int(v)
	}
	return int(v)
}
