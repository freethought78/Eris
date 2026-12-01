package main

import "github.com/freethought78/eris/helper/internal/vigem"

// newPad plugs in a virtual controller (Windows: the ViGEmBus driver,
// which Eris ships and installs once, Dev Notes #190).
func newPad(name string) (virtualPad, error) { return vigem.Create(name) }

// errNoPadDriver: the driver isn't installed (the app offers to install it).
var errNoPadDriver = vigem.ErrNoDriver
