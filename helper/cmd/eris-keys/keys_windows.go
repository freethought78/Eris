package main

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var getAsyncKeyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

func open(k key) (func() bool, string, error) {
	if err := getAsyncKeyState.Find(); err != nil {
		return nil, "", err
	}
	return func() bool {
		r, _, _ := getAsyncKeyState.Call(uintptr(k.vk))
		return r&0x8000 != 0
	}, fmt.Sprintf("virtual-key 0x%02X", k.vk), nil
}
