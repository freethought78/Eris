package main

/*
#cgo pkg-config: x11
#include <stdlib.h>
#include <X11/Xlib.h>

static Display *dpy;
static int eris_open(void) { dpy = XOpenDisplay(NULL); return dpy != NULL; }

// Every key code that gives the key (a keyboard can have several, and the
// first one X names isn't always the key pressed: Dev Notes #104, F7 on a
// laptop). Up to 8, in codes; returns how many.
static int eris_keycodes(const char *name, int *codes) {
	KeySym s = XStringToKeysym(name);
	if (s == NoSymbol) return 0;
	int min = 0, max = 0, per = 0, n = 0;
	XDisplayKeycodes(dpy, &min, &max);
	KeySym *map = XGetKeyboardMapping(dpy, min, max - min + 1, &per);
	if (!map) return 0;
	for (int k = min; k <= max && n < 8; k++) {
		for (int j = 0; j < per; j++) {
			if (map[(k - min) * per + j] == s) {
				codes[n++] = k;
				break;
			}
		}
	}
	XFree(map);
	return n;
}

static int eris_down(int *codes, int n) {
	char map[32];
	XQueryKeymap(dpy, map);
	for (int i = 0; i < n; i++) {
		if ((map[codes[i] / 8] >> (codes[i] % 8)) & 1) return 1;
	}
	return 0;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"
)

func open(k key) (func() bool, string, error) {
	if k.x11 == "" {
		return nil, "", errors.New("that key can't be watched on Linux yet")
	}
	if C.eris_open() == 0 {
		return nil, "", errors.New("no X11 display (Wayland isn't supported yet)")
	}
	name := C.CString(k.x11)
	defer C.free(unsafe.Pointer(name))
	codes := (*C.int)(C.calloc(8, C.size_t(unsafe.Sizeof(C.int(0)))))
	n := C.eris_keycodes(name, codes)
	if n == 0 {
		C.free(unsafe.Pointer(codes))
		return nil, "", errors.New("this keyboard has no key giving " + k.x11)
	}
	var desc []string
	for _, c := range unsafe.Slice(codes, int(n)) {
		desc = append(desc, fmt.Sprint(int(c)))
	}
	return func() bool { return C.eris_down(codes, n) != 0 }, "X11 keysym " + k.x11 + ", key codes " + strings.Join(desc, " "), nil
}
