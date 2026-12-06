package main

// PC sound into a call (Dev Notes #220): with -pc-sound, ptsend does only
// this: it captures everything this PC plays except the Eris app's own sound
// (and its children's: the call's voices never go back into it), and writes
// it to stdout as raw PCM, 48 kHz, 2 channels, signed 16-bit little-endian.
// The app sends it into the call as its own track. It stops when the app
// closes our stdin, or goes.

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/freethought78/eris/helper/internal/gameaudio"
)

var pcSound = flag.Bool("pc-sound", false, "only capture this PC's sound (without the Eris app's) to stdout as raw s16le 48 kHz stereo, until stdin closes")

func pcSoundOnly() {
	pid := *notPID
	if pid == 0 {
		pid = os.Getppid()
	}
	c, err := gameaudio.StartExcluding(pid)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pc sound: %v\n", err)
		os.Exit(2)
	}
	go func() {
		io.Copy(io.Discard, os.Stdin) // the app closed it, or went
		c.Stop()
		os.Exit(0)
	}()
	buf := make([]byte, gameaudio.Rate/50*gameaudio.Channels*2) // 20 ms
	for {
		n, err := c.Read(buf)
		if err != nil {
			fmt.Fprintf(os.Stderr, "pc sound: %v\n", err)
			c.Stop()
			os.Exit(1)
		}
		if _, err := os.Stdout.Write(buf[:n]); err != nil {
			c.Stop()
			os.Exit(0)
		}
	}
}
