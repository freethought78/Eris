//go:build !windows

package main

import "syscall"

// diskSpace: free and total bytes on the disk holding dir, for the daily
// check (health.go, DESIGN.md 16.12).
func diskSpace(dir string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize), nil
}
