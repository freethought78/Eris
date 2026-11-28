package main

import "github.com/freethought78/eris/helper/internal/uinput"

// newPad plugs in a virtual controller (Linux: uinput).
func newPad(name string) (virtualPad, error) { return uinput.Create(name) }
