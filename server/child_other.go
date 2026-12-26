//go:build !linux

package main

import "syscall"

// (Linux only: child_linux.go.)
func childProcAttr() *syscall.SysProcAttr { return nil }
