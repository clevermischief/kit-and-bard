//go:build unix

// Package diskspace reports space available to the running process.
package diskspace

import "golang.org/x/sys/unix"

// Available answers the bytes an unprivileged writer may still use on dir's disk.
func Available(dir string) (int64, bool) {
	var stat unix.Statfs_t
	if err := unix.Statfs(dir, &stat); err != nil {
		return 0, false
	}
	return int64(stat.Bavail) * int64(stat.Bsize), true //nolint:unconvert // stat.Bsize type varies across Unix architectures
}
