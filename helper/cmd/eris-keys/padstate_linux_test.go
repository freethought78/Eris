package main

import (
	"encoding/binary"
	"os"
	"testing"
)

// js events in the xpad layout become the pad's state; a button or a
// stick moved makes that controller the one reported.
func TestJoystickEvents(t *testing.T) {
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r := &padReader{devs: map[string]*jsDev{"js0": {name: "Pad A"}, "js1": {name: "Pad B"}}}
	ev := func(typ, n byte, v int16) {
		var b [8]byte
		binary.LittleEndian.PutUint16(b[4:], uint16(v))
		b[6], b[7] = typ, n
		wr.Write(b[:])
	}
	ev(0x81, 0, 1) // initial state: not a use
	ev(1, 0, 1)    // A down
	ev(2, 0, 20000)
	ev(2, 1, -12000)
	ev(2, 5, 32767) // RT fully in
	ev(2, 7, -32767)
	wr.Close()
	r.readDev("js1", rd)
	st, name, ok := r.read()
	if !ok || name != "Pad B" {
		t.Fatalf("reported %q (ok %v), want the one used, Pad B", name, ok)
	}
	if st.Buttons != bA|bUp || st.LX != 20000 || st.LY != -12000 || st.RT != 255 || st.LT != 0 {
		t.Fatalf("state %+v", st)
	}
}
