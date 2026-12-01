package main

import (
	"errors"

	"github.com/freethought78/eris/helper/internal/uinput"
)

// newPad plugs in a virtual controller (Linux: uinput).
func newPad(name string) (virtualPad, error) { return uinput.Create(name) }

// errNoPadDriver: Linux needs no driver of ours.
var errNoPadDriver = errors.New("no controller driver")
