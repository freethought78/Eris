package main

/*
#cgo pkg-config: x11
#include <stdlib.h>
#include <X11/Xlib.h>

static Display *dpy;
static int eris_open(void) { dpy = XOpenDisplay(NULL); return dpy != NULL; }
static int eris_keycode(const char *name) {
	KeySym s = XStringToKeysym(name);
	return s == NoSymbol ? 0 : XKeysymToKeycode(dpy, s);
}
static int eris_down(int code) {
	char map[32];
	XQueryKeymap(dpy, map);
	return (map[code / 8] >> (code % 8)) & 1;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func open(k key) (func() bool, error) {
	if k.x11 == "" {
		return nil, errors.New("that key can't be watched on Linux yet")
	}
	if C.eris_open() == 0 {
		return nil, errors.New("no X11 display (Wayland isn't supported yet)")
	}
	name := C.CString(k.x11)
	defer C.free(unsafe.Pointer(name))
	code := C.eris_keycode(name)
	if code == 0 {
		return nil, errors.New("this keyboard has no such key")
	}
	return func() bool { return C.eris_down(code) != 0 }, nil
}
