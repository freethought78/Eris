package main

import "github.com/freethought78/eris/helper/internal/vigem"

// newPad plugs in a virtual controller (Windows: the ViGEmBus driver).
func newPad(name string) (virtualPad, error) { return vigem.Create(name) }
