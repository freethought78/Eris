package main

import (
	"bufio"
	"io"
	"os"
	"time"
)

// watchPads prints "active" (at most once a second) while any game
// controller is used, until stdin closes.
func watchPads() {
	go func() {
		io.Copy(io.Discard, bufio.NewReader(os.Stdin))
		os.Exit(0)
	}()
	used := make(chan struct{}, 1)
	go padActivity(used)
	last := time.Time{}
	for range used {
		if time.Since(last) >= time.Second {
			last = time.Now()
			os.Stdout.WriteString("active\n")
		}
	}
}
