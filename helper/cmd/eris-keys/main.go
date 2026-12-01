// eris-keys watches one key for push-to-talk, wherever you are (in a game
// too), and prints "down" and "up" as it changes, one per line. The Eris
// app starts it with the key's name (a browser KeyboardEvent.code, such as
// "Backquote", "KeyV" or "F13") and stops it by closing its stdin.
//
// It only reads whether that one key is pressed (polling every 10 ms): it
// doesn't see what you type. Linux: X11 (not Wayland); Windows: the
// system's key state.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func main() {
	code := flag.String("key", "", "the key, as a browser KeyboardEvent.code (e.g. Backquote, KeyV, F13, CapsLock)")
	pads := flag.Bool("pads", false, `instead: print "active" (at most once a second) while a game controller is used, so a player isn't shown as away`)
	padState := flag.Bool("padstate", false, `instead: print the first controller's whole state when it changes (playing through the call)`)
	flag.Parse()
	if *padState {
		watchPadState()
		return
	}
	if *pads {
		watchPads()
		return
	}
	k, ok := keys[*code]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown key %q\n", *code)
		os.Exit(2)
	}
	pressed, desc, err := open(k)
	if err != nil {
		fmt.Fprintf(os.Stderr, "can't watch %s: %v\n", *code, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "watching %s (%s)\n", *code, desc)
	go func() { // the app closes our stdin to stop us
		io.Copy(io.Discard, bufio.NewReader(os.Stdin))
		os.Exit(0)
	}()
	out := bufio.NewWriter(os.Stdout)
	was := false
	for {
		now := pressed()
		if now != was {
			was = now
			if now {
				out.WriteString("down\n")
			} else {
				out.WriteString("up\n")
			}
			out.Flush()
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// key is how each system names a key: an X11 keysym name, a Windows
// virtual-key code.
type key struct {
	x11 string
	vk  int
}

var keys = map[string]key{
	"Backquote": {"grave", 0xC0}, "Minus": {"minus", 0xBD}, "Equal": {"equal", 0xBB},
	"BracketLeft": {"bracketleft", 0xDB}, "BracketRight": {"bracketright", 0xDD}, "Backslash": {"backslash", 0xDC},
	"Semicolon": {"semicolon", 0xBA}, "Quote": {"apostrophe", 0xDE}, "Comma": {"comma", 0xBC},
	"Period": {"period", 0xBE}, "Slash": {"slash", 0xBF}, "Space": {"space", 0x20}, "Tab": {"Tab", 0x09},
	"CapsLock": {"Caps_Lock", 0x14}, "ShiftLeft": {"Shift_L", 0xA0}, "ShiftRight": {"Shift_R", 0xA1},
	"ControlLeft": {"Control_L", 0xA2}, "ControlRight": {"Control_R", 0xA3}, "AltLeft": {"Alt_L", 0xA4},
	"AltRight": {"Alt_R", 0xA5}, "Insert": {"Insert", 0x2D}, "Delete": {"Delete", 0x2E}, "Home": {"Home", 0x24},
	"End": {"End", 0x23}, "PageUp": {"Prior", 0x21}, "PageDown": {"Next", 0x22}, "Pause": {"Pause", 0x13},
	"ScrollLock": {"Scroll_Lock", 0x91}, "Backspace": {"BackSpace", 0x08}, "Enter": {"Return", 0x0D},
	"ArrowUp": {"Up", 0x26}, "ArrowDown": {"Down", 0x28}, "ArrowLeft": {"Left", 0x25}, "ArrowRight": {"Right", 0x27},
	// Keys the reader didn't know before (Dev Notes, 2026-12-01: NumLock as
	// a push-to-mute key only worked while Eris had focus).
	"NumLock": {"Num_Lock", 0x90}, "NumpadAdd": {"KP_Add", 0x6B}, "NumpadSubtract": {"KP_Subtract", 0x6D},
	"NumpadMultiply": {"KP_Multiply", 0x6A}, "NumpadDivide": {"KP_Divide", 0x6F}, "NumpadDecimal": {"KP_Decimal", 0x6E},
	"NumpadEnter": {"KP_Enter", 0x0D}, "Escape": {"Escape", 0x1B}, "PrintScreen": {"Print", 0x2C},
	"ContextMenu": {"Menu", 0x5D}, "MetaLeft": {"Super_L", 0x5B}, "MetaRight": {"Super_R", 0x5C},
	// Mouse side buttons: Windows only for now.
	"MouseBack": {"", 0x05}, "MouseForward": {"", 0x06},
}

func init() {
	for c := 'A'; c <= 'Z'; c++ {
		keys["Key"+string(c)] = key{string(c + 'a' - 'A'), int(c)}
	}
	for d := '0'; d <= '9'; d++ {
		keys["Digit"+string(d)] = key{string(d), int(d)}
		keys["Numpad"+string(d)] = key{"KP_" + string(d), 0x60 + int(d-'0')}
	}
	for f := 1; f <= 24; f++ {
		keys[fmt.Sprintf("F%d", f)] = key{fmt.Sprintf("F%d", f), 0x70 + f - 1}
	}
}
