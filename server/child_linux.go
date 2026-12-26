//go:build linux

package main

import "syscall"

// childProcAttr: the server a window's keeper started (keeper.go) goes with
// it, also when the keeper can't stop it itself (killed, crashed).
func childProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
