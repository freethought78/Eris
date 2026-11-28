package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// padActivity reads the joystick devices (/dev/input/js*: readable by the
// person at the PC) and signals on every real button or stick move.
func padActivity(used chan<- struct{}) {
	var mu sync.Mutex
	open := map[string]bool{}
	for {
		paths, _ := filepath.Glob("/dev/input/js*")
		for _, p := range paths {
			mu.Lock()
			have := open[p]
			mu.Unlock()
			if have {
				continue
			}
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			mu.Lock()
			open[p] = true
			mu.Unlock()
			go func(p string, f *os.File) {
				defer func() {
					f.Close()
					mu.Lock()
					delete(open, p)
					mu.Unlock()
				}()
				var ev [8]byte // js_event: time u32, value s16, type u8, number u8
				for {
					if _, err := f.Read(ev[:]); err != nil {
						return
					}
					typ := ev[6]
					if typ&0x80 != 0 { // the state reported on opening, not a use
						continue
					}
					v := int16(binary.LittleEndian.Uint16(ev[4:6]))
					if typ&0x02 != 0 && v > -6000 && v < 6000 { // a stick resting near the middle
						continue
					}
					select {
					case used <- struct{}{}:
					default:
					}
				}
			}(p, f)
		}
		time.Sleep(5 * time.Second) // controllers plugged in later
	}
}
