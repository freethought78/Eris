package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"time"
)

// padState is one controller's whole state, as the player sends it to the
// host (helper/internal/pad): buttons in pad's bits, sticks with down and
// right positive (as SDL and Linux report them), triggers 0 to 255.
type padState struct {
	Buttons        uint16
	LX, LY, RX, RY int16
	LT, RT         uint8
}

// Button bits, as in helper/internal/pad.
const (
	bA uint16 = 1 << iota
	bB
	bX
	bY
	bLB
	bRB
	bBack
	bStart
	bGuide
	bLS
	bRS
	bUp
	bDown
	bLeft
	bRight
)

// watchPadState prints the first controller's state 250 times a second
// when it changes ("pad BUTTONS LX LY RX RY LT RT", and "pad NAME" when one
// is found), and "none" while there's none, until stdin closes. The Eris
// app sends it to the host when playing through the call: the browser's
// own controller reading proved unreliable (Dev Notes #72).
func watchPadState() {
	go func() {
		io.Copy(io.Discard, bufio.NewReader(os.Stdin))
		os.Exit(0)
	}()
	r := newPadReader()
	out := bufio.NewWriter(os.Stdout)
	last, lastName := "", ""
	for {
		st, name, ok := r.read()
		line := "none"
		if ok {
			if name != lastName {
				fmt.Fprintf(out, "name %s\n", name)
				lastName = name
			}
			line = fmt.Sprintf("pad %d %d %d %d %d %d %d", st.Buttons, st.LX, st.LY, st.RX, st.RY, st.LT, st.RT)
		} else {
			lastName = ""
		}
		if line != last {
			last = line
			out.WriteString(line + "\n")
			out.Flush()
		}
		time.Sleep(4 * time.Millisecond)
	}
}
