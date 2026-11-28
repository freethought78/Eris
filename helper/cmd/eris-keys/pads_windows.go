package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var xinputGetState = windows.NewLazySystemDLL("xinput1_4.dll").NewProc("XInputGetState")

// padActivity asks XInput about the four controller slots twice a second;
// a changed packet number means the controller was used.
func padActivity(used chan<- struct{}) {
	if xinputGetState.Find() != nil {
		select {} // no XInput: nothing to watch
	}
	var last [4]uint32
	for {
		for i := 0; i < 4; i++ {
			var st [16]byte // XINPUT_STATE: packet number, then the gamepad
			if r, _, _ := xinputGetState.Call(uintptr(i), uintptr(unsafe.Pointer(&st[0]))); r != 0 {
				continue
			}
			n := *(*uint32)(unsafe.Pointer(&st[0]))
			if last[i] != 0 && n != last[i] {
				select {
				case used <- struct{}{}:
				default:
				}
			}
			last[i] = n
		}
		time.Sleep(500 * time.Millisecond)
	}
}
